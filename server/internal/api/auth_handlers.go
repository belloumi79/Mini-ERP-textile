package api

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/belloumi79/Mini-ERP-textile/server/internal/auth"
	"github.com/belloumi79/Mini-ERP-textile/server/internal/db"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
)

type userDTO struct {
	ID          int64      `json:"id"`
	Username    string     `json:"username"`
	FullName    string     `json:"full_name"`
	Role        string     `json:"role"`
	Active      bool       `json:"active"`
	LastLoginAt *time.Time `json:"last_login_at"`
	CreatedAt   time.Time  `json:"created_at"`
}

const userCols = `id, username, full_name, role, active, last_login_at, created_at`

func scanUser(row pgx.Row) (userDTO, error) {
	var u userDTO
	err := row.Scan(&u.ID, &u.Username, &u.FullName, &u.Role, &u.Active, &u.LastLoginAt, &u.CreatedAt)
	return u, err
}

type tokenResponse struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token"`
	ExpiresAt    time.Time `json:"expires_at"`
	User         userDTO   `json:"user"`
}

func (s *Server) issueTokens(ctx context.Context, tx pgx.Tx, u userDTO, family string) (tokenResponse, error) {
	access, exp, err := s.Issuer.Issue(u.ID, u.Username, u.Role)
	if err != nil {
		return tokenResponse{}, err
	}
	rt, hash, err := auth.NewRefreshToken()
	if err != nil {
		return tokenResponse{}, err
	}
	if family == "" {
		_, err = tx.Exec(ctx, `INSERT INTO refresh_tokens(user_id, token_hash, family_id, expires_at)
			VALUES ($1,$2,gen_random_uuid(),$3)`, u.ID, hash, time.Now().Add(s.RefreshTTL))
	} else {
		_, err = tx.Exec(ctx, `INSERT INTO refresh_tokens(user_id, token_hash, family_id, expires_at)
			VALUES ($1,$2,$3::uuid,$4)`, u.ID, hash, family, time.Now().Add(s.RefreshTTL))
	}
	if err != nil {
		return tokenResponse{}, err
	}
	return tokenResponse{AccessToken: access, RefreshToken: rt, ExpiresAt: exp, User: u}, nil
}

var errBadLogin = &apiError{http.StatusUnauthorized, "identifiants_invalides", "Identifiant ou mot de passe incorrect"}

func (s *Server) login(c *gin.Context) {
	var in struct {
		Username string `json:"username" binding:"required"`
		Password string `json:"password" binding:"required"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		fail(c, badRequest("Identifiant et mot de passe requis"))
		return
	}
	key := in.Username + "|" + c.ClientIP()
	if !s.limiter.allow(key) {
		c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{"error": "trop_de_tentatives",
			"message": "Trop de tentatives, réessayez dans quelques minutes"})
		return
	}
	var hash string
	var u userDTO
	err := s.DB.QueryRow(c, `SELECT password_hash, `+userCols+` FROM users WHERE username=$1`, in.Username).
		Scan(&hash, &u.ID, &u.Username, &u.FullName, &u.Role, &u.Active, &u.LastLoginAt, &u.CreatedAt)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		fail(c, err)
		return
	}
	if err != nil || !u.Active || !auth.CheckPassword(hash, in.Password) {
		s.limiter.fail(key)
		fail(c, errBadLogin)
		return
	}
	s.limiter.reset(key)

	var out tokenResponse
	err = db.WithTx(c, s.DB, 0, func(tx pgx.Tx) error {
		// mise à jour technique : pas besoin d'audit utilisateur
		if _, err := tx.Exec(c, `UPDATE users SET last_login_at=now() WHERE id=$1`, u.ID); err != nil {
			return err
		}
		var err error
		out, err = s.issueTokens(c, tx, u, "")
		return err
	})
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

// refresh : rotation du jeton. Réutiliser un jeton déjà consommé révoque toute la famille.
func (s *Server) refresh(c *gin.Context) {
	var in struct {
		RefreshToken string `json:"refresh_token" binding:"required"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		fail(c, badRequest("refresh_token requis"))
		return
	}
	invalid := &apiError{http.StatusUnauthorized, "session_invalide", "Session expirée, reconnectez-vous"}
	var out tokenResponse
	err := db.WithTx(c, s.DB, 0, func(tx pgx.Tx) error {
		var id, uid int64
		var family string
		var exp time.Time
		var revoked *time.Time
		err := tx.QueryRow(c, `SELECT id, user_id, family_id::text, expires_at, revoked_at
			FROM refresh_tokens WHERE token_hash=$1 FOR UPDATE`, auth.HashToken(in.RefreshToken)).
			Scan(&id, &uid, &family, &exp, &revoked)
		if errors.Is(err, pgx.ErrNoRows) {
			return invalid
		}
		if err != nil {
			return err
		}
		if revoked != nil {
			// réutilisation détectée : on coupe la famille, validée même si la requête échoue
			if _, err := s.DB.Exec(context.Background(),
				`UPDATE refresh_tokens SET revoked_at=now() WHERE family_id=$1::uuid AND revoked_at IS NULL`, family); err != nil {
				return err
			}
			return invalid
		}
		if time.Now().After(exp) {
			return invalid
		}
		u, err := scanUser(tx.QueryRow(c, `SELECT `+userCols+` FROM users WHERE id=$1`, uid))
		if err != nil {
			return err
		}
		if !u.Active {
			return invalid
		}
		if _, err := tx.Exec(c, `UPDATE refresh_tokens SET revoked_at=now() WHERE id=$1`, id); err != nil {
			return err
		}
		out, err = s.issueTokens(c, tx, u, family)
		return err
	})
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func (s *Server) logout(c *gin.Context) {
	var in struct {
		RefreshToken string `json:"refresh_token"`
	}
	_ = c.ShouldBindJSON(&in)
	if in.RefreshToken != "" {
		_, err := s.DB.Exec(c, `UPDATE refresh_tokens SET revoked_at=now()
			WHERE family_id = (SELECT family_id FROM refresh_tokens WHERE token_hash=$1 AND user_id=$2)
			AND revoked_at IS NULL`, auth.HashToken(in.RefreshToken), userID(c))
		if err != nil {
			fail(c, err)
			return
		}
	}
	c.Status(http.StatusNoContent)
}

func (s *Server) me(c *gin.Context) {
	u, err := scanUser(s.DB.QueryRow(c, `SELECT `+userCols+` FROM users WHERE id=$1`, userID(c)))
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, u)
}

func (s *Server) changePassword(c *gin.Context) {
	var in struct {
		Current string `json:"current_password" binding:"required"`
		New     string `json:"new_password" binding:"required"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		fail(c, badRequest("Mot de passe actuel et nouveau requis"))
		return
	}
	var hash string
	if err := s.DB.QueryRow(c, `SELECT password_hash FROM users WHERE id=$1`, userID(c)).Scan(&hash); err != nil {
		fail(c, err)
		return
	}
	if !auth.CheckPassword(hash, in.Current) {
		fail(c, &apiError{http.StatusBadRequest, "mot_de_passe_incorrect", "Mot de passe actuel incorrect"})
		return
	}
	newHash, err := auth.HashPassword(in.New)
	if err != nil {
		fail(c, badRequest(err.Error()))
		return
	}
	err = db.WithTx(c, s.DB, userID(c), func(tx pgx.Tx) error {
		if _, err := tx.Exec(c, `UPDATE users SET password_hash=$1 WHERE id=$2`, newHash, userID(c)); err != nil {
			return err
		}
		_, err := tx.Exec(c, `UPDATE refresh_tokens SET revoked_at=now() WHERE user_id=$1 AND revoked_at IS NULL`, userID(c))
		return err
	})
	if err != nil {
		fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// loginLimiter : 5 échecs en 10 minutes par (identifiant, IP) => blocage temporaire.
type loginLimiter struct {
	mu   sync.Mutex
	hits map[string][]time.Time
}

func newLoginLimiter() *loginLimiter { return &loginLimiter{hits: map[string][]time.Time{}} }

const (
	maxFailures   = 5
	failureWindow = 10 * time.Minute
)

func (l *loginLimiter) recent(key string) []time.Time {
	cut := time.Now().Add(-failureWindow)
	var keep []time.Time
	for _, t := range l.hits[key] {
		if t.After(cut) {
			keep = append(keep, t)
		}
	}
	l.hits[key] = keep
	return keep
}

func (l *loginLimiter) allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.recent(key)) < maxFailures
}

func (l *loginLimiter) fail(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.hits[key] = append(l.recent(key), time.Now())
}

func (l *loginLimiter) reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.hits, key)
}
