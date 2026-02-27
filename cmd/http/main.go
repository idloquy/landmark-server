package main

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"
	"github.com/google/uuid"

	"github.com/idloquy/landmark-server/pkg/api"
	"github.com/idloquy/landmark-server/cmd/http/database"
)

type Handler struct {
	db database.Database
}

func (h *Handler) CreateMarkGroup(c *gin.Context) {
	var markGroupReq api.RequestMarkGroup
	if err := c.BindJSON(&markGroupReq); err != nil {
		c.JSON(http.StatusBadRequest, api.ErrorResponse { Message: err.Error() })
		return
	}

	if len(markGroupReq.Marks) == 0 {
		c.JSON(http.StatusBadRequest, api.ErrorResponse { Message: "mark group should have at least one mark" })
		return
	}

	var dbMarks []database.Mark
	for _, mark := range markGroupReq.Marks {
		dbMarks = append(dbMarks, apiRequestMarkToDatabaseMark(mark))
	}

	markGroup, editToken, err := h.db.CreateMarkGroup(markGroupReq.Name, dbMarks)
	if err != nil {
		switch {
			default:
				log.WithFields(log.Fields{"error": err}).Warn("Error while adding mark group")
				c.JSON(http.StatusInternalServerError, api.ErrorResponse { Message: "internal server error" })
		}
		return
	}

	c.Header("Location", fmt.Sprintf("/v1/mark-groups/%s", markGroup.ID))
	c.JSON(http.StatusCreated, api.SuccessResponse[api.OwnedMarkGroupResponse] {
		Response: api.OwnedMarkGroupResponse{
			Group: databaseMarkGroupToAPIMarkGroup(markGroup),
			EditToken: editToken,
		},
	})
}

func (h *Handler) DeleteMarkGroup(c *gin.Context) {
	groupID := c.MustGet("groupID").(uuid.UUID)

	if err := h.db.DeleteMarkGroup(groupID); err != nil {
		switch {
		case errors.Is(err, database.ErrNoSuchMarkGroup):
			c.JSON(http.StatusNotFound, api.ErrorResponse { Message: "unknown mark group ID" })
		default:
			log.WithFields(log.Fields{"error": err, "id": groupID}).Warn("Error while deleting mark group")
			c.JSON(http.StatusInternalServerError, api.ErrorResponse { Message: "internal server error" })
		}
		return
	}

	c.JSON(http.StatusNoContent, nil)
}

func (h *Handler) GetMarkGroup(c *gin.Context) {
	groupID := c.MustGet("groupID").(uuid.UUID)
	authenticated := c.GetBool("authenticated")

	markGroup, err := h.db.GetMarkGroup(groupID)
	if err != nil {
		switch {
		case errors.Is(err, database.ErrNoSuchMarkGroup):
			c.JSON(http.StatusNotFound, api.ErrorResponse { Message: "unknown group ID" })
		default:
			log.WithFields(log.Fields{"error": err, "id": groupID}).Warn("Error while getting mark group")
			c.JSON(http.StatusInternalServerError, api.ErrorResponse { Message: "internal server error" })
		}
		return
	}

	c.JSON(http.StatusOK, api.SuccessResponse[api.MarkGroupResponse] {
		Response: api.MarkGroupResponse {
			Group: databaseMarkGroupToAPIMarkGroup(markGroup),
			Editable: authenticated,
		},
	})
}

func (h *Handler) CreateMark(c *gin.Context) {
	groupID := c.MustGet("groupID").(uuid.UUID)

	var reqMark api.RequestMark
	if err := c.BindJSON(&reqMark); err != nil {
		c.JSON(http.StatusBadRequest, api.ErrorResponse { Message: err.Error() })
		return
	}

	mark, err := h.db.CreateMark(groupID, reqMark.Latitude, reqMark.Longitude, reqMark.Description)
	if err != nil {
		switch {
		case errors.Is(err, database.ErrNoSuchMarkGroup):
			c.JSON(http.StatusNotFound, api.ErrorResponse { "unknown group ID" })
		default:
			log.WithFields(log.Fields{"error": err, "groupID": groupID}).Warn("Error while creating mark")
			c.JSON(http.StatusInternalServerError, api.ErrorResponse { Message: "internal server error" })
		}
		return
	}

	c.Header("Location", fmt.Sprintf("/v1/mark-groups/%s/marks/%s", groupID, mark.ID))
	c.JSON(http.StatusCreated, api.SuccessResponse[api.MarkResponse] {
		Response: api.MarkResponse {
			Mark: databaseMarkToAPIMark(mark),
		},
	})
}

func (h *Handler) DeleteMark(c *gin.Context) {
	groupID := c.MustGet("groupID").(uuid.UUID)
	id := c.MustGet("id").(uuid.UUID)

	if err := h.db.DeleteMark(groupID, id); err != nil {
		switch {
		case errors.Is(err, database.ErrNoSuchMarkGroup):
			c.JSON(http.StatusNotFound, api.ErrorResponse { "unknown group ID" })
		case errors.Is(err, database.ErrNoSuchMark):
			c.JSON(http.StatusNotFound, api.ErrorResponse { "unknown mark ID" })
		default:
			log.WithFields(log.Fields{"groupID": groupID, "id": id, "error": err}).Warn("Error while deleting mark")
			c.JSON(http.StatusInternalServerError, api.ErrorResponse { "internal server error" })
		}
		return
	}

	c.JSON(http.StatusNoContent, nil)
}

func (h *Handler) EditMark(c *gin.Context) {
	groupID := c.MustGet("groupID").(uuid.UUID)
	id := c.MustGet("id").(uuid.UUID)

	var mark api.Mark
	if err := c.BindJSON(&mark); err != nil {
		c.JSON(http.StatusBadRequest, api.ErrorResponse { err.Error() })
		return
	}

	if err := h.db.UpdateMark(groupID, apiMarkToDatabaseMark(mark)); err != nil {
		switch {
		case errors.Is(err, database.ErrNoSuchMarkGroup):
			c.JSON(http.StatusNotFound, api.ErrorResponse { "unknown group ID" })
		case errors.Is(err, database.ErrNoSuchMark):
			c.JSON(http.StatusNotFound, api.ErrorResponse { "unknown mark ID" })
		default:
			log.WithFields(log.Fields{"groupID": groupID, "id": id, "error": err}).Warn("Error while updating mark")
			c.JSON(http.StatusInternalServerError, api.ErrorResponse { Message: "internal server error" })
		}
		return
	}

	c.JSON(http.StatusNoContent, nil)
	return
}

func GroupIDParser() gin.HandlerFunc {
	return func(c *gin.Context) {
		groupID := c.Param("groupID")
		if groupID == "" {
			panic("unexpected empty groupID")
		}

		id, err := uuid.Parse(groupID)
		if err != nil {
			c.JSON(http.StatusBadRequest, api.ErrorResponse { Message: "invalid group ID: should be a UUID" })
			c.Abort()
			return
		}

		c.Set("groupID", id)

		c.Next()
	}
}

func MarkIDParser() gin.HandlerFunc {
	return func(c *gin.Context) {
		idParam := c.Param("id")
		if idParam == "" {
			panic("unexpected empty ID")
		}

		id, err := uuid.Parse(idParam)
		if err != nil {
			c.JSON(http.StatusBadRequest, api.ErrorResponse { Message: "invalid mark ID: should be a UUID" })
			c.Abort()
			return
		}

		c.Set("id", id)

		c.Next()
	}
}

func authenticate(db database.Database, groupID uuid.UUID, authHeaders []string) (bool, error) {
	for _, header := range authHeaders {
		fields := strings.Split(header, " ")
		if len(fields) != 2 {
			continue
		}

		token, err := api.NewEditToken(fields[1])
		if err != nil {
			continue
		}

		validToken, err := db.Authenticate(groupID, apiEditTokenToDatabaseEditToken(token))
		if err != nil {
			return false, err
		}

		if validToken {
			return true, nil
		}
	}
	return false, nil
}

func OptionalAuthenticationHandler(db database.Database) gin.HandlerFunc {
	return func(c *gin.Context) {
		groupID := c.MustGet("groupID").(uuid.UUID)

		authHeaders := c.Request.Header.Values("Authentication")
		if len(authHeaders) == 0 {
			c.Next()
			return
		}

		validToken, err := authenticate(db, groupID, authHeaders)

		if err != nil {
			switch {
			case errors.Is(err, database.ErrNoSuchMarkGroup):
				c.JSON(http.StatusNotFound, api.ErrorResponse { "unknown mark group ID" })
			default:
				log.WithFields(log.Fields{"groupID": groupID, "headers": authHeaders, "error": err}).Warn("Error while authenticating")
				c.JSON(http.StatusInternalServerError, api.ErrorResponse { "internal server error" })
			}
		}

		if validToken {
			c.Set("authenticated", true)
		}

		c.Next()
	}
}

func AuthenticationHandler(db database.Database) gin.HandlerFunc {
	return func(c *gin.Context) {
		groupID := c.MustGet("groupID").(uuid.UUID)

		authHeaders := c.Request.Header.Values("Authentication")
		validToken, err := authenticate(db, groupID, authHeaders)
		if err != nil {
			switch {
			case errors.Is(err, database.ErrNoSuchMarkGroup):
				c.JSON(http.StatusNotFound, api.ErrorResponse { "unknown mark group ID" })
			default:
				log.WithFields(log.Fields{"groupID": groupID, "headers": authHeaders, "error": err}).Warn("Error while authenticating")
				c.JSON(http.StatusInternalServerError, api.ErrorResponse { "internal server error" })
			}
			c.Abort()
			return
		}

		if validToken {
			c.Next()
			return
		}

		c.JSON(http.StatusForbidden, api.ErrorResponse { Message: "forbidden" })
		c.Abort()
	}
}

func Logger() gin.HandlerFunc {
	return func(c *gin.Context) {
		log.Infof("%s %s", c.Request.Method, c.Request.URL)
		c.Next()
	}
}

func main() {
	cfg, err := ParseEnv()
	if err != nil {
		log.Fatal("Error parsing env: ", err)
	}

	if cfg.Mode == ModeDebug {
		log.SetLevel(log.DebugLevel)
	}
	log.Debug("Using config: ", cfg)

	db, err := database.NewPostgresDatabase(cfg.PostgresHost, cfg.PostgresUser, cfg.PostgresPassword, cfg.PostgresDatabase, cfg.PostgresPort, cfg.PostgresDisableSSL)
	if err != nil {
		log.Fatal("Error opening database: ", err)
	}

	ginMode := "release"
	if cfg.Mode == ModeDebug {
		ginMode = "debug"
	}
	gin.SetMode(ginMode)

	h := &Handler{db}

	router := gin.New()
	router.SetTrustedProxies(nil)
	router.Use(Logger())
	v1 := router.Group("/v1")
	v1.POST("/mark-groups", h.CreateMarkGroup)

	authGroupOperationsV1 := router.Group("/v1")
	authGroupOperationsV1.Use(GroupIDParser(), AuthenticationHandler(db))
	authGroupOperationsV1.DELETE("/mark-groups/:groupID", h.DeleteMarkGroup)
	authGroupOperationsV1.POST("/mark-groups/:groupID/marks", h.CreateMark)

	groupOperationsV1 := router.Group("/v1")
	groupOperationsV1.Use(GroupIDParser(), OptionalAuthenticationHandler(db))
	groupOperationsV1.GET("/mark-groups/:groupID", h.GetMarkGroup)

	authMarkOperationsV1 := router.Group("/v1")
	authMarkOperationsV1.Use(GroupIDParser(), MarkIDParser(), AuthenticationHandler(db))
	authMarkOperationsV1.DELETE("/mark-groups/:groupID/marks/:id", h.DeleteMark)
	authMarkOperationsV1.PUT("/mark-groups/:groupID/marks/:id", h.EditMark)

	if cfg.TLSCertPath == "" {
		log.Infof("Listening on %s", cfg.ListenAddress)
		log.Fatal(router.Run(cfg.ListenAddress))
	} else {
		log.Infof("Listening on %s with TLS", cfg.ListenAddress)
		log.Fatal(router.RunTLS(cfg.ListenAddress, cfg.TLSCertPath, cfg.TLSKeyPath))
	}
}
