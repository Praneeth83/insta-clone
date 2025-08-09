package main

import (
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"time"

	"like-backend/config"
	"like-backend/handlers"
	"like-backend/models"
	"like-backend/websocket"

	"github.com/golang-jwt/jwt/v5"
	jwtmiddleware "github.com/labstack/echo-jwt/v4"
	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

var (
	db        *gorm.DB
	hub       *websocket.Hub
	jwtSecret = []byte("supersecretkey123") // ideally from env
)

type Claims struct {
	Username string `json:"username"`
	jwt.RegisteredClaims
}

func main() {
	db = config.ConnectDB()

	if err := db.AutoMigrate(&models.User{}, &models.Item{}, &models.Like{}); err != nil {
		log.Fatal("Failed to migrate database:", err)
	}

	hub = websocket.NewHub()
	go hub.Run()

	e := echo.New()
	e.Use(middleware.Logger())
	e.Use(middleware.Recover())
	e.Use(middleware.CORS())

	e.POST("/signup", signupHandler)
	e.POST("/login", loginHandler)

	r := e.Group("")
	r.Use(jwtmiddleware.WithConfig(jwtmiddleware.Config{
		SigningKey: jwtSecret,
	}))
	r.POST("/api/items", createItemHandler)
	r.GET("/api/items", getItemsHandler)
	r.POST("/api/items/:id/like", postLikeHandler)
	e.GET("/ws", websocket.HandleWebSocket(hub))

	e.Logger.Fatal(e.Start(":4000"))
}

func signupHandler(c echo.Context) error {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
	}
	if req.Username == "" || req.Password == "" {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "username and password required"})
	}

	var existing models.User
	if err := db.Where("username = ?", req.Username).First(&existing).Error; err == nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "username already exists"})
	}

	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "could not hash password"})
	}

	user := models.User{
		Username: req.Username,
		Password: string(hashedPassword),
	}
	if err := db.Create(&user).Error; err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "could not create user"})
	}

	return c.JSON(http.StatusCreated, map[string]string{"message": "user created"})
}

func loginHandler(c echo.Context) error {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
	}
	if req.Username == "" || req.Password == "" {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "username and password required"})
	}

	var user models.User
	if err := db.Where("username = ?", req.Username).First(&user).Error; err != nil {
		return c.JSON(http.StatusUnauthorized, map[string]string{"error": "invalid credentials"})
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(req.Password)); err != nil {
		return c.JSON(http.StatusUnauthorized, map[string]string{"error": "invalid credentials"})
	}

	expirationTime := time.Now().Add(24 * time.Hour)
	claims := &Claims{
		Username: user.Username,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(expirationTime),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenString, err := token.SignedString(jwtSecret)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "could not create token"})
	}

	return c.JSON(http.StatusOK, map[string]interface{}{"token": tokenString})
}

func getItemsHandler(c echo.Context) error {
	userToken := c.Get("user").(*jwt.Token)
	claims := userToken.Claims.(jwt.MapClaims)
	username := claims["username"].(string)

	user, err := handlers.GetOrCreateUser(db, username)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "db error"})
	}

	items, err := handlers.GetAllItemsWithLikes(db, user.ID)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "db error"})
	}

	return c.JSON(http.StatusOK, items)
}

func postLikeHandler(c echo.Context) error {
	userToken := c.Get("user").(*jwt.Token)
	claims := userToken.Claims.(jwt.MapClaims)
	username := claims["username"].(string)

	itemIdStr := c.Param("id")
	itemID, err := strconv.ParseUint(itemIdStr, 10, 64)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid item id"})
	}

	itemExists := db.First(&models.Item{}, itemID).Error == nil
	if !itemExists {
		return c.JSON(http.StatusNotFound, map[string]string{"error": "item not found"})
	}

	liked, likeCount, err := handlers.ToggleLike(db, username, uint(itemID))
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "db error"})
	}

	likeInfoMap, err := handlers.GetLikeInfo(db)
	if err == nil {
		msg := map[string]interface{}{
			"type": "likes_update",
			"data": likeInfoMap,
		}
		msgJSON, _ := json.Marshal(msg)
		hub.Broadcast(msgJSON)
	}

	return c.JSON(http.StatusOK, map[string]interface{}{
		"liked":     liked,
		"likeCount": likeCount,
	})
}

func createItemHandler(c echo.Context) error {
	userToken := c.Get("user").(*jwt.Token)
	claims := userToken.Claims.(jwt.MapClaims)
	username := claims["username"].(string)

	item := models.Item{}
	if err := db.Create(&item).Error; err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "could not create item"})
	}

	likeCountsMap, err := handlers.GetLikeCounts(db)
	if err == nil {
		msg := map[string]interface{}{
			"type": "likes_update",
			"data": likeCountsMap,
		}
		msgJSON, _ := json.Marshal(msg)
		hub.Broadcast(msgJSON)
	}

	return c.JSON(http.StatusCreated, map[string]interface{}{
		"message": "item created",
		"item":    item,
		"creator": username,
	})
}
