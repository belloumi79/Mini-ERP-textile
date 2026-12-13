// Package api expose l'API REST /api/v1.
package api

import (
	"net/http"
	"strings"
	"time"

	"github.com/belloumi79/Mini-ERP-textile/server/internal/auth"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Server struct {
	DB         *pgxpool.Pool
	Issuer     auth.Issuer
	RefreshTTL time.Duration
	Origins    string
	limiter    *loginLimiter
}

func New(db *pgxpool.Pool, iss auth.Issuer, refreshTTL time.Duration, origins string) *Server {
	return &Server{DB: db, Issuer: iss, RefreshTTL: refreshTTL, Origins: origins, limiter: newLoginLimiter()}
}

const ctxUserID, ctxRole, ctxUsername = "uid", "role", "username"

func (s *Server) Router() *gin.Engine {
	r := gin.New()
	r.Use(gin.Logger(), gin.Recovery(), s.cors())

	r.GET("/", s.home)

	v1 := r.Group("/api/v1")
	v1.GET("/health", s.health)
	v1.POST("/auth/login", s.login)
	v1.POST("/auth/refresh", s.refresh)

	p := v1.Group("", s.requireAuth())
	p.POST("/auth/logout", s.logout)
	p.GET("/auth/me", s.me)
	p.POST("/auth/change-password", s.changePassword)

	admin := p.Group("", requireRole(auth.RoleAdmin))
	admin.GET("/users", s.listUsers)
	admin.POST("/users", s.createUser)
	admin.PATCH("/users/:id", s.updateUser)
	admin.POST("/users/:id/reset-password", s.resetPassword)

	p.GET("/audit", requireRole(auth.RoleAdmin, auth.RoleDirection), s.listAudit)

	p.GET("/articles/:id/matrix", s.articleMatrix)
	p.POST("/articles/:id/variants/generate",
		requireRole(auth.RoleAdmin, auth.RoleDirection, auth.RoleChefProduction), s.generateVariants)

	s.mountStock(p)
	s.mountProduction(p)
	for _, res := range resources {
		s.mountResource(p, res)
	}
	return r
}

func (s *Server) health(c *gin.Context) {
	if err := s.DB.Ping(c); err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"status": "db_down"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "ok", "time": time.Now().UTC()})
}

// home : page d'accueil lisible dans un navigateur, pour vérifier que le serveur tourne.
func (s *Server) home(c *gin.Context) {
	etat, couleur := "Serveur en marche, base de données connectée", "#1b7f3b"
	if err := s.DB.Ping(c); err != nil {
		etat, couleur = "Serveur en marche, mais la base de données ne répond pas", "#b00020"
	}
	c.Header("Content-Type", "text/html; charset=utf-8")
	c.String(http.StatusOK, `<!doctype html><html lang="fr"><head><meta charset="utf-8"><title>Mini-ERP Textile</title>
<style>body{font-family:sans-serif;max-width:640px;margin:60px auto;color:#222;line-height:1.5}h1{color:#1f4e79}.ok{color:%s;font-weight:bold}</style></head>
<body><h1>Mini-ERP Textile Loi 72</h1><p class="ok">%s</p>
<p>Ce serveur n'a pas d'écran dans le navigateur. Utilisez l'application <b>Mini-ERP Textile</b> sur les postes
(Windows, Linux) ou les tablettes Android, et saisissez l'adresse de cette page dans <b>Serveur</b> sur l'écran de connexion.</p>
<p>Identifiant : <b>admin</b>, mot de passe : celui du fichier « premier accès ».</p></body></html>`, couleur, etat)
}

func (s *Server) requireAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		h := c.GetHeader("Authorization")
		if !strings.HasPrefix(h, "Bearer ") {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "non_authentifie", "message": "Connexion requise"})
			return
		}
		uid, claims, err := s.Issuer.Parse(strings.TrimPrefix(h, "Bearer "))
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "jeton_invalide", "message": "Session expirée"})
			return
		}
		c.Set(ctxUserID, uid)
		c.Set(ctxRole, claims.Role)
		c.Set(ctxUsername, claims.Username)
		c.Next()
	}
}

// requireRole laisse passer ADMIN et les rôles listés.
func requireRole(roles ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !hasRole(c, roles) {
			fail(c, forbidden())
			return
		}
		c.Next()
	}
}

func hasRole(c *gin.Context, roles []string) bool {
	r := c.GetString(ctxRole)
	if r == auth.RoleAdmin {
		return true
	}
	for _, x := range roles {
		if x == r {
			return true
		}
	}
	return false
}

func userID(c *gin.Context) int64 { return c.GetInt64(ctxUserID) }

func (s *Server) cors() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Access-Control-Allow-Origin", s.Origins)
		c.Header("Access-Control-Allow-Headers", "Authorization, Content-Type")
		c.Header("Access-Control-Allow-Methods", "GET, POST, PATCH, DELETE, OPTIONS")
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}
