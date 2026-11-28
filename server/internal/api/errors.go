package api

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// apiError : erreur métier avec code HTTP et message en français.
type apiError struct {
	Status  int
	Code    string
	Message string
}

func (e *apiError) Error() string { return e.Message }

func badRequest(msg string) error { return &apiError{http.StatusBadRequest, "requete_invalide", msg} }
func notFound() error            { return &apiError{http.StatusNotFound, "introuvable", "Enregistrement introuvable"} }
func forbidden() error {
	return &apiError{http.StatusForbidden, "acces_refuse", "Votre rôle ne permet pas cette action"}
}

// fail traduit une erreur Go/PostgreSQL en réponse JSON.
func fail(c *gin.Context, err error) {
	var ae *apiError
	if errors.As(err, &ae) {
		c.AbortWithStatusJSON(ae.Status, gin.H{"error": ae.Code, "message": ae.Message})
		return
	}
	if errors.Is(err, pgx.ErrNoRows) {
		c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": "introuvable", "message": "Enregistrement introuvable"})
		return
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		switch pg.Code {
		case "23505":
			c.AbortWithStatusJSON(http.StatusConflict, gin.H{"error": "doublon", "message": "Cette valeur existe déjà", "detail": pg.Detail})
			return
		case "23503":
			c.AbortWithStatusJSON(http.StatusConflict, gin.H{"error": "reference", "message": "Référence liée invalide ou enregistrement encore utilisé", "detail": pg.Detail})
			return
		case "23502":
			c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "champ_obligatoire", "message": "Champ obligatoire manquant: " + pg.ColumnName})
			return
		case "23514":
			c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "contrainte", "message": "Valeur non autorisée", "detail": pg.Message})
			return
		case "22P02", "22003", "22007", "22008", "22023":
			c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "format", "message": "Format de valeur invalide", "detail": pg.Message})
			return
		}
	}
	c.Error(err)
	c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "erreur_interne", "message": "Erreur interne du serveur"})
}
