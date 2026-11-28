package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/belloumi79/Mini-ERP-textile/server/internal/auth"
	"github.com/belloumi79/Mini-ERP-textile/server/internal/db"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func (s *Server) listUsers(c *gin.Context) {
	rows, err := s.DB.Query(c, `SELECT `+userCols+` FROM users ORDER BY username`)
	if err != nil {
		fail(c, err)
		return
	}
	defer rows.Close()
	out := []userDTO{}
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			fail(c, err)
			return
		}
		out = append(out, u)
	}
	c.JSON(http.StatusOK, gin.H{"items": out, "total": len(out)})
}

func (s *Server) createUser(c *gin.Context) {
	var in struct {
		Username string `json:"username" binding:"required"`
		FullName string `json:"full_name" binding:"required"`
		Role     string `json:"role" binding:"required"`
		Password string `json:"password" binding:"required"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		fail(c, badRequest("username, full_name, role et password sont requis"))
		return
	}
	in.Username = strings.ToLower(strings.TrimSpace(in.Username))
	if !auth.ValidRole(in.Role) {
		fail(c, badRequest("Rôle inconnu"))
		return
	}
	hash, err := auth.HashPassword(in.Password)
	if err != nil {
		fail(c, badRequest(err.Error()))
		return
	}
	var u userDTO
	err = db.WithTx(c, s.DB, userID(c), func(tx pgx.Tx) error {
		var err error
		u, err = scanUser(tx.QueryRow(c, `INSERT INTO users(username, full_name, role, password_hash)
			VALUES ($1,$2,$3,$4) RETURNING `+userCols, in.Username, in.FullName, in.Role, hash))
		return err
	})
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusCreated, u)
}

func (s *Server) updateUser(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		fail(c, notFound())
		return
	}
	var in struct {
		FullName *string `json:"full_name"`
		Role     *string `json:"role"`
		Active   *bool   `json:"active"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		fail(c, badRequest("Corps JSON invalide"))
		return
	}
	if in.Role != nil && !auth.ValidRole(*in.Role) {
		fail(c, badRequest("Rôle inconnu"))
		return
	}
	if id == userID(c) && ((in.Active != nil && !*in.Active) || (in.Role != nil && *in.Role != auth.RoleAdmin)) {
		fail(c, badRequest("Vous ne pouvez pas désactiver ni rétrograder votre propre compte"))
		return
	}
	var u userDTO
	err = db.WithTx(c, s.DB, userID(c), func(tx pgx.Tx) error {
		var err error
		u, err = scanUser(tx.QueryRow(c, `UPDATE users SET
			full_name = COALESCE($2, full_name), role = COALESCE($3, role), active = COALESCE($4, active)
			WHERE id=$1 RETURNING `+userCols, id, in.FullName, in.Role, in.Active))
		if err != nil {
			return err
		}
		if !u.Active {
			_, err = tx.Exec(c, `UPDATE refresh_tokens SET revoked_at=now() WHERE user_id=$1 AND revoked_at IS NULL`, id)
		}
		return err
	})
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, u)
}

func (s *Server) resetPassword(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		fail(c, notFound())
		return
	}
	var in struct {
		Password string `json:"password" binding:"required"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		fail(c, badRequest("password requis"))
		return
	}
	hash, err := auth.HashPassword(in.Password)
	if err != nil {
		fail(c, badRequest(err.Error()))
		return
	}
	err = db.WithTx(c, s.DB, userID(c), func(tx pgx.Tx) error {
		tag, err := tx.Exec(c, `UPDATE users SET password_hash=$1 WHERE id=$2`, hash, id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return notFound()
		}
		_, err = tx.Exec(c, `UPDATE refresh_tokens SET revoked_at=now() WHERE user_id=$1 AND revoked_at IS NULL`, id)
		return err
	})
	if err != nil {
		fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// listAudit : journal filtrable par table, enregistrement, utilisateur.
func (s *Server) listAudit(c *gin.Context) {
	limit, offset := paging(c)
	q := `SELECT jsonb_build_object('id', a.id, 'table_name', a.table_name, 'record_id', a.record_id,
	        'action', a.action, 'user_id', a.user_id, 'username', u.username, 'changed_at', a.changed_at,
	        'old_data', a.old_data, 'new_data', a.new_data)
	      FROM audit_log a LEFT JOIN users u ON u.id = a.user_id WHERE true`
	var args []any
	add := func(cond string, v any) {
		args = append(args, v)
		q += " AND " + strings.ReplaceAll(cond, "?", "$"+strconv.Itoa(len(args)))
	}
	if v := c.Query("table"); v != "" {
		add("a.table_name = ?", v)
	}
	if v := c.Query("record_id"); v != "" {
		add("a.record_id = ?", v)
	}
	if v := c.Query("user_id"); v != "" {
		add("a.user_id::text = ?", v)
	}
	if v := c.Query("from"); v != "" {
		add("a.changed_at >= ?::timestamptz", v)
	}
	if v := c.Query("to"); v != "" {
		add("a.changed_at < ?::timestamptz", v)
	}
	args = append(args, limit, offset)
	q += " ORDER BY a.id DESC LIMIT $" + strconv.Itoa(len(args)-1) + " OFFSET $" + strconv.Itoa(len(args))
	items, err := queryJSON(c, s.DB, q, args...)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// EnsureAdmin crée le premier administrateur si la table users est vide.
func EnsureAdmin(ctx context.Context, pool *pgxpool.Pool, username, password string) (bool, error) {
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&n); err != nil {
		return false, err
	}
	if n > 0 {
		return false, nil
	}
	if password == "" {
		return false, errMissingAdminPassword
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return false, err
	}
	_, err = pool.Exec(ctx, `INSERT INTO users(username, full_name, role, password_hash)
		VALUES ($1, 'Administrateur', 'ADMIN', $2)`, username, hash)
	return err == nil, err
}

var errMissingAdminPassword = &apiError{0, "config", "Base vide : définissez ADMIN_PASSWORD (8 caractères min.) pour créer le premier administrateur"}

// queryJSON exécute une requête qui renvoie une colonne jsonb par ligne.
func queryJSON(ctx context.Context, q interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}, sql string, args ...any) ([]json.RawMessage, error) {
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []json.RawMessage{}
	for rows.Next() {
		var b []byte
		if err := rows.Scan(&b); err != nil {
			return nil, err
		}
		out = append(out, json.RawMessage(b))
	}
	return out, rows.Err()
}

func paging(c *gin.Context) (int, int) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "100"))
	offset, _ := strconv.Atoi(c.DefaultQuery("offset", "0"))
	if limit <= 0 || limit > 1000 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}
	return limit, offset
}
