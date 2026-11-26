package main

import (
	"log"
	"os"
	"strings"

	"be-ready-store/internal/handlers"
	"be-ready-store/internal/storage"

	"github.com/gin-gonic/gin"
)

func main() {
	dbURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if dbURL == "" {
		log.Fatal("DATABASE_URL environment variable is not set")
	}

	jwtSecret := []byte(strings.TrimSpace(os.Getenv("JWT_SECRET")))
	if len(jwtSecret) < 32 {
		log.Fatal("JWT_SECRET (32+ chars) is required")
	}

	// Initialize PostgreSQL Connection Pool
	storage.InitDB()
	if storage.DB != nil {
		defer storage.DB.Close()
	}

	orderStore := NewPGOrderStore(storage.DB)

	r := gin.Default()

    	// Health check endpoint
    	r.GET("/healthz", func(c *gin.Context) {
    		c.String(200, "ok")
    	})

    	// Serve the storefront UI at the root URL
    	r.StaticFile("/", "./static/index.html")
    	r.Static("/js", "./static/js")

	// API routes
	v1 := r.Group("/api/v1")
	{
		v1.GET("/bundles", handlers.GetBundles)
		v1.GET("/bundles/:id", handlers.GetBundleByID)
		v1.GET("/items", handlers.ListItems)
		v1.POST("/checkout", handlers.CreateCheckout)
		v1.GET("/orders", gin.WrapH(OrdersHandler(orderStore, jwtSecret)))
		v1.POST("/checkout/amazon", handlers.CreateAmazonCheckout)
	}

	// Use dynamic port for cloud deployment, fallback to 8080 locally
	port := strings.TrimSpace(os.Getenv("PORT"))
	if port == "" {
		port = "8080"
	}

	if err := r.Run(":" + port); err != nil {
		log.Fatal(err)
	}
}