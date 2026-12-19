package service

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"math/big"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/BloomHealthApp/bloom-health-service/config"
	"github.com/BloomHealthApp/bloom-health-service/pkg/constants"
	"github.com/BloomHealthApp/bloom-health-service/pkg/domain/bo"
	"github.com/BloomHealthApp/bloom-health-service/pkg/domain/dto/request"
	"github.com/BloomHealthApp/bloom-health-service/pkg/domain/dto/response"
	"github.com/BloomHealthApp/bloom-health-service/pkg/domain/models/dao"
	"github.com/BloomHealthApp/bloom-health-service/pkg/drivers"
	apperrors "github.com/BloomHealthApp/bloom-health-service/pkg/errors"
	"github.com/BloomHealthApp/bloom-health-service/pkg/infrastructure/mongorepo"
	"github.com/BloomHealthApp/bloom-health-service/pkg/infrastructure/transport/smtp"
	"github.com/BloomHealthApp/bloom-health-service/pkg/logger"
	"github.com/BloomHealthApp/bloom-health-service/pkg/utils"
	"github.com/BloomHealthApp/bloom-health-service/pkg/utils/clock"
)

// IAuthService implements email-OTP and Google sign-up and sign-in (no passwords), short-lived JWT access
// tokens and rotating refresh tokens.
type IAuthService interface {
	// RequestSignUp emails a code to req.Email and returns the challenge to verify. req must already be
	// validated and normalized (E.164 phone, lower-case email). 409 already_registered when the email or
	// phone belongs to an account; 429 during the per-account resend cooldown. No account is created yet.
	RequestSignUp(ctx context.Context, req *request.SignUpReq) (*response.ChallengeResponse, apperrors.IHttpError)
	// RequestSignIn looks the account up by email or phone and mails the code to the email on file.
	// It always returns a challenge: for an unknown identifier (or an internal failure) the challengeId
	// is a random decoy that can never verify and nothing is sent, so accounts cannot be enumerated.
	RequestSignIn(ctx context.Context, req *request.SignInReq) (*response.ChallengeResponse, apperrors.IHttpError)
	// VerifyOTP consumes the challenge (single use). A sign-up challenge first creates the user, private
	// space, default habits and settings from the pending name/phone/email.
	VerifyOTP(ctx context.Context, req *request.OTPVerifyReq) (*response.AuthResponse, apperrors.IHttpError)
	// SignInWithGoogle signs in with a verified Google ID token: the account linked to that Google id, else the
	// account with the same (Google-verified) email, which gets linked, else a new account with no phone and its
	// private space (IsNewUser set). 401 for a bad token or an account past its deletion date; 409
	// already_registered when the email is already linked to a different Google account.
	SignInWithGoogle(ctx context.Context, req *request.GoogleSignInReq) (*response.AuthResponse, apperrors.IHttpError)
	// RequestPhoneChange mails a code to the signed-in user's email to confirm saving req.Phone. 409 when the
	// phone belongs to another account; 429 during the resend cooldown. Nothing is saved yet.
	RequestPhoneChange(ctx context.Context, actor *bo.Actor, req *request.PhoneChangeReq) (*response.ChallengeResponse, apperrors.IHttpError)
	// ConfirmPhoneChange consumes the actor's own phone-change challenge and returns the phone to save. A wrong
	// code is a 400, not a 401: the caller is signed in, and a 401 would make clients treat the session as expired.
	ConfirmPhoneChange(ctx context.Context, actor *bo.Actor, req *request.OTPVerifyReq) (string, apperrors.IHttpError)
	// Refresh rotates a refresh token. Reusing a rotated token more than RefreshReuseGrace later revokes the whole family.
	Refresh(ctx context.Context, req *request.RefreshTokenReq) (*response.AuthResponse, apperrors.IHttpError)
	Logout(ctx context.Context, req *request.RefreshTokenReq) apperrors.IHttpError
	// Authenticate verifies an access token and resolves user and membership from the database.
	// Roles are never read from the client or the token.
	Authenticate(ctx context.Context, accessToken string) (*bo.Actor, apperrors.IHttpError)
}

type authService struct {
	log         logger.ILogger
	users       mongorepo.IUserRepo
	memberships mongorepo.IMembershipRepo
	accounts    mongorepo.IAccountRepo
	otps        mongorepo.IOTPRepo
	sessions    mongorepo.ISessionRepo
	failures    mongorepo.IAuthFailureRepo
	mailer      smtp.IMailer
	provision   IProvisionService
	google      drivers.IGoogleVerifier
	defaultTZ   string
	clock       clock.Clock
	secret      []byte
	issuer      string
	resendAfter time.Duration
	reviewEmail string
	reviewCode  string
}

func NewAuthService(log logger.ILogger, cfg *config.Store, users mongorepo.IUserRepo, memberships mongorepo.IMembershipRepo,
	accounts mongorepo.IAccountRepo, otps mongorepo.IOTPRepo, sessions mongorepo.ISessionRepo, failures mongorepo.IAuthFailureRepo, mailer smtp.IMailer,
	provision IProvisionService, google drivers.IGoogleVerifier, clk clock.Clock) IAuthService {
	return &authService{log: log, users: users, memberships: memberships, accounts: accounts, otps: otps, sessions: sessions, failures: failures, mailer: mailer,
		provision: provision, google: google, defaultTZ: cfg.DefaultTZ, clock: clk, secret: []byte(cfg.AccessSecret), issuer: cfg.Issuer, resendAfter: cfg.OTPResendAfter,
		reviewEmail: cfg.ReviewEmail, reviewCode: cfg.ReviewCode}
}

func internalErr(log logger.ILogger, ctx context.Context, msg string, err error) apperrors.IHttpError {
	if isTimeout(err) {
		return unavailableErr(log, ctx, msg, err)
	}
	log.Error(ctx, msg, map[string]any{"err": err.Error()})
	return apperrors.InternalServerError("something went wrong")
}

// isTimeout reports a database call that ran out of time (the request deadline or the driver's own), which is
// temporary, unlike a real bug.
func isTimeout(err error) bool {
	return errors.Is(err, context.DeadlineExceeded) || mongo.IsTimeout(err) || mongo.IsNetworkError(err)
}

// unavailableErr logs err and answers 503, which clients treat as temporary and safe to retry.
func unavailableErr(log logger.ILogger, ctx context.Context, msg string, err error) apperrors.IHttpError {
	log.Error(ctx, msg, map[string]any{"err": err.Error()})
	return apperrors.ServiceUnavailableError("service is busy, please try again")
}

func (s *authService) otpHash(challengeID, code string) string {
	h := hmac.New(sha256.New, s.secret)
	h.Write([]byte("otp|" + challengeID + "|" + code))
	return hex.EncodeToString(h.Sum(nil))
}

func sha(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func randomCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}

func randomToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// cooldown returns the newest challenge mailed to email while it is still inside the resend window.
func failureKey(email string) string { return sha("signin:" + email) }

// lockedOut answers 429 once the account has had AuthMaxFailures wrong codes in the current window, counted on
// every instance. A failed lookup lets the request through: the per-challenge and per-identifier limits still apply.
func (s *authService) lockedOut(ctx context.Context, email string) apperrors.IHttpError {
	now := s.clock.Now()
	n, until, err := s.failures.Get(ctx, failureKey(email), now)
	if err != nil {
		s.log.Error(ctx, "auth failures lookup failed", map[string]any{"err": err.Error()})
		return nil
	}
	if n < constants.AuthMaxFailures {
		return nil
	}
	return apperrors.TooManyRequestsError("too many wrong codes, please try again later",
		strconv.Itoa(int(math.Ceil(until.Sub(now).Seconds()))))
}

func (s *authService) recordFailure(ctx context.Context, email string) {
	if _, _, err := s.failures.Add(ctx, failureKey(email), s.clock.Now(), constants.AuthFailureWindow); err != nil {
		s.log.Error(ctx, "auth failures update failed", map[string]any{"err": err.Error()})
	}
}

func (s *authService) cooldown(ctx context.Context, email string) (*dao.OTPChallenge, time.Duration) {
	cur, err := s.otps.LatestByEmail(ctx, email)
	if err != nil {
		return nil, 0
	}
	if wait := cur.CreatedAt.Add(s.resendAfter).Sub(s.clock.Now()); wait > 0 {
		return cur, wait
	}
	return nil, 0
}

// sendChallenge stores a new challenge for email, retires the previous one and mails the code.
func (s *authService) sendChallenge(ctx context.Context, purpose, email, name, phone, avatarID, genderID string) (string, error) {
	id, err := randomToken()
	if err != nil {
		return "", err
	}
	// Security: only sign-in for the configured review account gets the fixed code. Sign-up and phone changes are always
	// mailed, so the account must first be created through a real emailed code.
	review := purpose == dao.OTPPurposeSignIn && s.reviewEmail != "" && email == s.reviewEmail
	code := s.reviewCode
	if !review {
		if code, err = randomCode(); err != nil {
			return "", err
		}
	}
	prev, _ := s.otps.LatestByEmail(ctx, email)
	now := s.clock.Now()
	ch := &dao.OTPChallenge{ChallengeID: id, Purpose: purpose, Email: email, PendingName: name, PendingPhone: phone, PendingAvatar: avatarID, PendingGender: genderID,
		CodeHash: s.otpHash(id, code), CreatedAt: now, ExpiresAt: now.Add(constants.OTPTTL)}
	if err := s.otps.Save(ctx, ch); err != nil {
		return "", fmt.Errorf("save challenge: %w", err)
	}
	if prev != nil && prev.ChallengeID != id {
		_ = s.otps.Delete(ctx, prev.ChallengeID) // only the newest code stays valid
	}
	if review {
		s.log.Info(ctx, "signin: review account, code not mailed", nil)
		return id, nil
	}
	kind := smtp.OTPSignIn
	switch purpose {
	case dao.OTPPurposeSignUp:
		kind = smtp.OTPSignUp
	case dao.OTPPurposePhoneChange:
		kind = smtp.OTPPhoneChange
	}
	subject, text, html := smtp.OTPEmail(kind, name, code, int(constants.OTPTTL.Minutes()))
	if err := s.mailer.Send(ctx, email, subject, text, html); err != nil {
		return "", fmt.Errorf("send mail: %w", err)
	}
	return id, nil
}

func (s *authService) RequestSignUp(ctx context.Context, req *request.SignUpReq) (*response.ChallengeResponse, apperrors.IHttpError) {
	taken := apperrors.AlreadyRegisteredError("an account with this email or phone already exists")
	if _, err := s.users.ByEmail(ctx, req.Email); err == nil {
		return nil, taken
	} else if !apperrors.IsNotFound(err) {
		return nil, internalErr(s.log, ctx, "signup: email lookup failed", err)
	}
	if _, err := s.users.ByPhone(ctx, req.Phone); err == nil {
		return nil, taken
	} else if !apperrors.IsNotFound(err) {
		return nil, internalErr(s.log, ctx, "signup: phone lookup failed", err)
	}
	if herr := s.lockedOut(ctx, req.Email); herr != nil {
		return nil, herr
	}
	if cur, wait := s.cooldown(ctx, req.Email); cur != nil {
		return nil, apperrors.TooManyRequestsError("a code was just sent, please wait before requesting another",
			strconv.Itoa(int(math.Ceil(wait.Seconds()))))
	}
	id, err := s.sendChallenge(ctx, dao.OTPPurposeSignUp, req.Email, req.Name, req.Phone, deref(req.Avatar), deref(req.Gender))
	if err != nil {
		return nil, internalErr(s.log, ctx, "signup: could not issue code", err)
	}
	return &response.ChallengeResponse{Status: "sent", ChallengeID: id}, nil
}

func (s *authService) RequestSignIn(ctx context.Context, req *request.SignInReq) (*response.ChallengeResponse, apperrors.IHttpError) {
	// Sign-in says when there's no account (the user chose clear errors over hiding which emails and phones are
	// registered); the per-identifier and per-IP limits are what slow down anyone probing numbers.
	notFound := apperrors.AccountNotFoundError("no account uses this email or phone")
	var (
		u   *dao.User
		err error
	)
	if req.IsEmail {
		u, err = s.users.ByEmail(ctx, req.Identifier)
	} else {
		u, err = s.users.ByPhone(ctx, req.Identifier)
	}
	if apperrors.IsNotFound(err) {
		if !req.IsEmail {
			// Never log the number. This shows how often phone sign-in finds no account.
			s.log.Info(ctx, "signin: no account for phone", nil)
		}
		return nil, notFound
	}
	if err != nil {
		return nil, internalErr(s.log, ctx, "signin: lookup failed", err)
	}
	if s.eraseIfOverdue(ctx, u) {
		return nil, notFound // the grace period is over: the account no longer exists
	}
	email := request.NormalizeEmail(u.Email)
	masked := utils.MaskEmail(email)
	if herr := s.lockedOut(ctx, email); herr != nil {
		return nil, herr
	}
	if cur, _ := s.cooldown(ctx, email); cur != nil && cur.Purpose == dao.OTPPurposeSignIn {
		return &response.ChallengeResponse{Status: "sent", ChallengeID: cur.ChallengeID, MaskedEmail: masked}, nil // code already mailed
	}
	id, err := s.sendChallenge(ctx, dao.OTPPurposeSignIn, email, "", "", "", "")
	if err != nil {
		return nil, internalErr(s.log, ctx, "signin: could not issue code", err)
	}
	return &response.ChallengeResponse{Status: "sent", ChallengeID: id, MaskedEmail: masked}, nil
}

func (s *authService) VerifyOTP(ctx context.Context, req *request.OTPVerifyReq) (*response.AuthResponse, apperrors.IHttpError) {
	invalid := apperrors.UnauthorizedError("invalid or expired code")
	if req.ChallengeID == "" {
		return nil, invalid
	}
	ch, err := s.otps.Get(ctx, req.ChallengeID)
	if err != nil {
		return nil, invalid
	}
	now := s.clock.Now()
	if now.After(ch.ExpiresAt) || ch.Attempts >= constants.OTPMaxAttempts {
		_ = s.otps.Delete(ctx, ch.ChallengeID)
		return nil, invalid
	}
	if herr := s.lockedOut(ctx, ch.Email); herr != nil {
		return nil, herr
	}
	if subtle.ConstantTimeCompare([]byte(s.otpHash(ch.ChallengeID, req.Code)), []byte(ch.CodeHash)) != 1 {
		if n, _ := s.otps.AddAttempt(ctx, ch.ChallengeID); n >= constants.OTPMaxAttempts {
			_ = s.otps.Delete(ctx, ch.ChallengeID)
		}
		s.recordFailure(ctx, ch.Email)
		return nil, invalid
	}
	if err := s.otps.Delete(ctx, ch.ChallengeID); err != nil {
		return nil, internalErr(s.log, ctx, "otp: delete failed", err)
	}
	_ = s.failures.Clear(ctx, failureKey(ch.Email))
	var u *dao.User
	switch ch.Purpose {
	case dao.OTPPurposeSignUp:
		u, err = s.provision.EnsureAccount(ctx, ch.PendingName, ch.PendingPhone, ch.PendingAvatar, ch.PendingGender, ch.Email, s.defaultTZ)
		if apperrors.IsConflict(err) { // phone (or email) taken between request and verify: unique-index race
			return nil, apperrors.AlreadyRegisteredError("an account with this email or phone already exists")
		}
		if err != nil {
			return nil, internalErr(s.log, ctx, "otp: account provisioning failed", err)
		}
	case dao.OTPPurposeSignIn:
		u, err = s.users.ByEmail(ctx, ch.Email)
		if apperrors.IsNotFound(err) {
			return nil, invalid
		}
		if err != nil {
			return nil, internalErr(s.log, ctx, "otp: user lookup failed", err)
		}
		if s.eraseIfOverdue(ctx, u) {
			return nil, invalid
		}
	default:
		return nil, invalid
	}
	return s.issue(ctx, u, uuid.NewString())
}

func (s *authService) RequestPhoneChange(ctx context.Context, actor *bo.Actor, req *request.PhoneChangeReq) (*response.ChallengeResponse, apperrors.IHttpError) {
	if actor.User.Phone != nil && *actor.User.Phone == req.Phone {
		return nil, apperrors.BadRequestError("this is already your phone number")
	}
	if other, err := s.users.ByPhone(ctx, req.Phone); err == nil && other.ID != actor.User.ID {
		return nil, apperrors.AlreadyRegisteredError("an account with this phone already exists")
	} else if err != nil && !apperrors.IsNotFound(err) {
		return nil, internalErr(s.log, ctx, "phone change: lookup failed", err)
	}
	email := request.NormalizeEmail(actor.User.Email)
	if cur, wait := s.cooldown(ctx, email); cur != nil {
		return nil, apperrors.TooManyRequestsError("please wait before requesting another code", strconv.Itoa(int(wait.Seconds())+1))
	}
	id, err := s.sendChallenge(ctx, dao.OTPPurposePhoneChange, email, "", req.Phone, "", "")
	if err != nil {
		return nil, internalErr(s.log, ctx, "phone change: could not issue code", err)
	}
	return &response.ChallengeResponse{Status: "sent", ChallengeID: id}, nil
}

func (s *authService) ConfirmPhoneChange(ctx context.Context, actor *bo.Actor, req *request.OTPVerifyReq) (string, apperrors.IHttpError) {
	invalid := apperrors.BadRequestError("that code is not valid or has expired")
	ch, err := s.otps.Get(ctx, req.ChallengeID)
	if err != nil {
		return "", invalid
	}
	// Checked before the code, so another user's or a sign-in challenge is left untouched.
	if ch.Purpose != dao.OTPPurposePhoneChange || ch.Email != request.NormalizeEmail(actor.User.Email) || ch.PendingPhone == "" {
		return "", invalid
	}
	if s.clock.Now().After(ch.ExpiresAt) || ch.Attempts >= constants.OTPMaxAttempts {
		_ = s.otps.Delete(ctx, ch.ChallengeID)
		return "", invalid
	}
	if subtle.ConstantTimeCompare([]byte(s.otpHash(ch.ChallengeID, req.Code)), []byte(ch.CodeHash)) != 1 {
		if n, _ := s.otps.AddAttempt(ctx, ch.ChallengeID); n >= constants.OTPMaxAttempts {
			_ = s.otps.Delete(ctx, ch.ChallengeID)
		}
		return "", invalid
	}
	if err := s.otps.Delete(ctx, ch.ChallengeID); err != nil {
		return "", internalErr(s.log, ctx, "phone change: delete failed", err)
	}
	return ch.PendingPhone, nil
}

func (s *authService) SignInWithGoogle(ctx context.Context, req *request.GoogleSignInReq) (*response.AuthResponse, apperrors.IHttpError) {
	id, err := s.google.Verify(ctx, req.IDToken)
	if errors.Is(err, drivers.ErrGoogleSignInOff) {
		return nil, apperrors.NotFoundError("no such route")
	}
	if err != nil {
		s.log.Info(ctx, "google sign-in: token rejected", map[string]any{"err": err.Error()})
		return nil, apperrors.UnauthorizedError("invalid google token")
	}
	u, created, herr := s.googleUser(ctx, id, true)
	if herr != nil {
		return nil, herr
	}
	resp, herr := s.issue(ctx, u, uuid.NewString())
	if herr != nil {
		return nil, herr
	}
	resp.IsNewUser = created
	return resp, nil
}

// googleUser finds, links or creates the account for a verified Google identity and reports whether it created one.
// With retry, a unique-index clash is looked up once more: two first sign-ins with one Google account can race,
// and the winner's account then exists.
func (s *authService) googleUser(ctx context.Context, id *drivers.GoogleIdentity, retry bool) (*dao.User, bool, apperrors.IHttpError) {
	invalid := apperrors.UnauthorizedError("invalid google token")
	u, err := s.users.ByGoogleSub(ctx, id.Subject)
	if err == nil {
		if s.eraseIfOverdue(ctx, u) {
			return nil, false, invalid
		}
		return u, false, nil
	}
	if !apperrors.IsNotFound(err) {
		return nil, false, internalErr(s.log, ctx, "google sign-in: user lookup failed", err)
	}
	clash := func() (*dao.User, bool, apperrors.IHttpError) {
		if retry {
			return s.googleUser(ctx, id, false)
		}
		return nil, false, apperrors.AlreadyRegisteredError("an account with this email already exists")
	}
	created := false
	u, err = s.users.ByEmail(ctx, id.Email)
	switch {
	case err == nil:
		if s.eraseIfOverdue(ctx, u) {
			return nil, false, invalid
		}
		if u.GoogleSub != nil {
			return nil, false, apperrors.AlreadyRegisteredError("this email is linked to another Google account")
		}
	case apperrors.IsNotFound(err):
		u, err = s.provision.EnsureAccount(ctx, id.Name, "", "", "", id.Email, s.defaultTZ)
		if apperrors.IsConflict(err) {
			return clash()
		}
		if err != nil {
			return nil, false, internalErr(s.log, ctx, "google sign-in: account provisioning failed", err)
		}
		created = true
	default:
		return nil, false, internalErr(s.log, ctx, "google sign-in: user lookup failed", err)
	}
	// Security: linking by email is safe only because Verify requires email_verified from Google.
	u.GoogleSub = &id.Subject
	u.UpdatedAt = s.clock.Now().UTC()
	if err := s.users.Save(ctx, u); err != nil {
		if apperrors.IsConflict(err) {
			return clash()
		}
		return nil, false, internalErr(s.log, ctx, "google sign-in: link failed", err)
	}
	if !created {
		s.log.Info(ctx, "google sign-in: linked to existing account", map[string]any{"userId": u.ID})
	}
	return u, created, nil
}

// issue mints an access/refresh pair for a new session in the given family and renders the response.
func (s *authService) issue(ctx context.Context, u *dao.User, family string) (*response.AuthResponse, apperrors.IHttpError) {
	now := s.clock.Now()
	claims := jwt.RegisteredClaims{Subject: u.ID, Issuer: s.issuer, IssuedAt: jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(constants.AccessTokenTTL)), ID: uuid.NewString()}
	at, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(s.secret)
	if err != nil {
		return nil, internalErr(s.log, ctx, "token signing failed", err)
	}
	rt, err := randomToken()
	if err != nil {
		return nil, internalErr(s.log, ctx, "refresh token generation failed", err)
	}
	err = s.sessions.Save(ctx, &dao.RefreshSession{ID: uuid.NewString(), FamilyID: family, UserID: u.ID,
		TokenHash: sha(rt), ExpiresAt: now.Add(constants.RefreshTokenTTL), CreatedAt: now})
	if err != nil {
		return nil, internalErr(s.log, ctx, "session save failed", err)
	}
	m, err := s.memberships.ForUser(ctx, u.ID)
	if err != nil {
		if apperrors.IsNotFound(err) {
			return nil, apperrors.ForbiddenError("not a member of a shared space")
		}
		return nil, unavailableErr(s.log, ctx, "membership lookup failed", err)
	}
	return &response.AuthResponse{AccessToken: at, RefreshToken: rt, ExpiresIn: int(constants.AccessTokenTTL.Seconds()),
		User: buildUserResponse(ctx, s.users, s.memberships, u, m)}, nil
}

// Refresh rotates a refresh token. A database failure is never a 401: the app signs the user out on 401, and that
// wipes their unsynced changes.
func (s *authService) Refresh(ctx context.Context, req *request.RefreshTokenReq) (*response.AuthResponse, apperrors.IHttpError) {
	invalid := apperrors.UnauthorizedError("invalid refresh token")
	hash := sha(req.RefreshToken)
	sess, herr := s.liveSession(ctx, hash, invalid)
	if herr != nil {
		return nil, herr
	}
	if sess.UsedAt == nil {
		ok, err := s.sessions.MarkUsed(ctx, sess.ID)
		if err != nil {
			return nil, internalErr(s.log, ctx, "session rotate failed", err)
		}
		if !ok {
			// Used or revoked since we read it: decide again on the fresh record.
			if sess, herr = s.liveSession(ctx, hash, invalid); herr != nil {
				return nil, herr
			}
			if sess.UsedAt == nil {
				return nil, unavailableErr(s.log, ctx, "session rotate failed", errors.New("session changed during rotation"))
			}
		}
	}
	if sess.UsedAt != nil && s.clock.Now().Sub(*sess.UsedAt) > constants.RefreshReuseGrace {
		// Reuse after the grace window suggests a stolen token.
		_ = s.sessions.RevokeFamily(ctx, sess.FamilyID)
		return nil, invalid
	}
	u, err := s.users.ByID(ctx, sess.UserID)
	if err != nil {
		if apperrors.IsNotFound(err) {
			return nil, invalid
		}
		return nil, unavailableErr(s.log, ctx, "refresh user lookup failed", err)
	}
	return s.issue(ctx, u, sess.FamilyID)
}

// liveSession loads the session for a refresh token hash: 401 if it is unknown, revoked or expired, 503 if the
// database fails.
func (s *authService) liveSession(ctx context.Context, hash string, invalid apperrors.IHttpError) (*dao.RefreshSession, apperrors.IHttpError) {
	sess, err := s.sessions.ByHash(ctx, hash)
	if err != nil {
		if apperrors.IsNotFound(err) {
			return nil, invalid
		}
		return nil, unavailableErr(s.log, ctx, "refresh session lookup failed", err)
	}
	if sess.RevokedAt != nil || s.clock.Now().After(sess.ExpiresAt) {
		return nil, invalid
	}
	return sess, nil
}

func (s *authService) Logout(ctx context.Context, req *request.RefreshTokenReq) apperrors.IHttpError {
	sess, err := s.sessions.ByHash(ctx, sha(req.RefreshToken))
	if err != nil {
		return nil // unknown token: nothing to revoke, never reveal
	}
	if err := s.sessions.RevokeFamily(ctx, sess.FamilyID); err != nil {
		return internalErr(s.log, ctx, "logout failed", err)
	}
	return nil
}

func (s *authService) Authenticate(ctx context.Context, accessToken string) (*bo.Actor, apperrors.IHttpError) {
	claims := &jwt.RegisteredClaims{}
	_, err := jwt.ParseWithClaims(accessToken, claims, func(*jwt.Token) (any, error) { return s.secret, nil },
		jwt.WithValidMethods([]string{"HS256"}), jwt.WithIssuer(s.issuer), jwt.WithTimeFunc(s.clock.Now), jwt.WithExpirationRequired())
	if errors.Is(err, jwt.ErrTokenExpired) {
		return nil, apperrors.TokenExpiredError("access token expired")
	}
	if err != nil || claims.Subject == "" {
		return nil, apperrors.UnauthorizedError("invalid token")
	}
	u, err := s.users.ByID(ctx, claims.Subject)
	if apperrors.IsNotFound(err) {
		return nil, apperrors.UnauthorizedError("invalid token")
	}
	if err != nil {
		// Not 401: a database hiccup must not make the app refresh tokens or sign the user out.
		return nil, unavailableErr(s.log, ctx, "user lookup failed", err)
	}
	if overdue(u, s.clock.Now()) {
		return nil, apperrors.UnauthorizedError("invalid token")
	}
	m, err := s.memberships.ForUser(ctx, claims.Subject)
	if err != nil {
		if apperrors.IsNotFound(err) {
			return nil, apperrors.ForbiddenError("not a member of a shared space")
		}
		return nil, unavailableErr(s.log, ctx, "membership lookup failed", err)
	}
	actor := &bo.Actor{User: u, Membership: m, DeleteAfter: u.DeleteAfter}
	if actor.DeleteAfter == nil && !m.Role.IsOwner() {
		// A viewer loses access as soon as the space owner asks for deletion: the whole space is going away.
		if owner := s.spaceOwner(ctx, m.SpaceID); owner != nil {
			actor.DeleteAfter = owner.DeleteAfter
		}
	}
	return actor, nil
}

func (s *authService) spaceOwner(ctx context.Context, spaceID string) *dao.User {
	members, err := s.memberships.MembersOfSpace(ctx, spaceID)
	if err != nil {
		return nil
	}
	for _, mm := range members {
		if mm.Role.IsOwner() {
			if ou, err := s.users.ByID(ctx, mm.UserID); err == nil {
				return ou
			}
		}
	}
	return nil
}

// eraseIfOverdue erases an account whose deletion grace period has ended, in case the daily purge hasn't run yet,
// and reports whether it did. Nobody can sign in to or restore an account after its deletion date.
func (s *authService) eraseIfOverdue(ctx context.Context, u *dao.User) bool {
	if !overdue(u, s.clock.Now()) {
		return false
	}
	if err := eraseAccount(ctx, s.accounts, s.memberships, u); err != nil {
		s.log.Error(ctx, "account purge at sign-in failed", map[string]any{"err": err.Error()})
	} else {
		s.log.Info(ctx, "account erased at sign-in", map[string]any{"userId": u.ID})
	}
	return true
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
