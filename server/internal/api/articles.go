package api

import (
	"net/http"

	"github.com/belloumi79/Mini-ERP-textile/server/internal/db"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
)

// generateVariants crée les SKU manquants : coloris de l'article × tailles de sa grille.
// SKU = CODEARTICLE-CODECOULEUR-TAILLE (idempotent).
func (s *Server) generateVariants(c *gin.Context) {
	id, err := parseID(c)
	if err != nil {
		fail(c, err)
		return
	}
	var created int64
	err = db.WithTx(c, s.DB, userID(c), func(tx pgx.Tx) error {
		var exists bool
		if err := tx.QueryRow(c, `SELECT EXISTS(SELECT 1 FROM articles WHERE id=$1)`, id).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return notFound()
		}
		tag, err := tx.Exec(c, `
			INSERT INTO article_variants (article_id, color_id, size_item_id, sku)
			SELECT a.id, ac.color_id, s.id, upper(a.code || '-' || col.code || '-' || s.size_code)
			FROM articles a
			JOIN article_colors ac ON ac.article_id = a.id
			JOIN colors col ON col.id = ac.color_id
			JOIN size_grid_items s ON s.grid_id = a.size_grid_id
			WHERE a.id = $1
			ON CONFLICT (article_id, color_id, size_item_id) DO NOTHING`, id)
		created = tag.RowsAffected()
		return err
	})
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"created": created})
}

// articleMatrix renvoie la grille coloris × tailles de l'article avec l'id de chaque variante.
func (s *Server) articleMatrix(c *gin.Context) {
	id, err := parseID(c)
	if err != nil {
		fail(c, err)
		return
	}
	var b []byte
	err = s.DB.QueryRow(c, `
		SELECT jsonb_build_object(
		  'article', to_jsonb(a),
		  'sizes', COALESCE((SELECT jsonb_agg(jsonb_build_object('id', s.id, 'size_code', s.size_code) ORDER BY s.position, s.id)
		                     FROM size_grid_items s WHERE s.grid_id = a.size_grid_id), '[]'::jsonb),
		  'colors', COALESCE((SELECT jsonb_agg(jsonb_build_object('id', col.id, 'code', col.code, 'label', col.label) ORDER BY col.code)
		                      FROM article_colors ac JOIN colors col ON col.id = ac.color_id WHERE ac.article_id = a.id), '[]'::jsonb),
		  'variants', COALESCE((SELECT jsonb_agg(jsonb_build_object('id', v.id, 'color_id', v.color_id,
		                          'size_item_id', v.size_item_id, 'sku', v.sku, 'barcode', v.barcode, 'active', v.active))
		                        FROM article_variants v WHERE v.article_id = a.id), '[]'::jsonb))
		FROM articles a WHERE a.id = $1`, id).Scan(&b)
	if err != nil {
		fail(c, err)
		return
	}
	c.Data(http.StatusOK, "application/json; charset=utf-8", b)
}
