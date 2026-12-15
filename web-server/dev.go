package main

import (
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// Dev mode (DOT_DEV=1) is for trying live sessions on one computer: only
// the live routes, no database, no Google. Anyone is who their token
// says: the app sends "dev:ann" when started with DOT_DEV_USER=ann. Never
// run it where others can reach it.
func runDev() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8787"
	}
	gin.SetMode(gin.ReleaseMode)
	s := &Server{now: time.Now, live: newLiveHub(time.Now)}
	r := gin.New()
	r.Use(gin.Recovery(), requestLog())
	r.GET("/healthz", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"ok": true, "dev": true}) })
	a := r.Group("/", func(c *gin.Context) {
		name, ok := strings.CutPrefix(bearer(c.GetHeader("Authorization")), "dev:")
		if !ok || name == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "dev server: start the app with DOT_DEV_USER=<name>"})
			return
		}
		c.Set("user", User{ID: "dev-" + name, Email: name + "@dev.local", Name: strings.ToUpper(name[:1]) + name[1:] + " (test)"})
		c.Next()
	})
	s.liveRoutes(a)
	addr := "127.0.0.1:" + port // this computer only
	log.Printf("dev server (live sessions only) on http://%s", addr)
	srv := &http.Server{Addr: addr, Handler: r, ReadHeaderTimeout: 10 * time.Second, WriteTimeout: 30 * time.Second}
	log.Fatal(srv.ListenAndServe())
}
