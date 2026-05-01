package main

import (
	"github.com/aky/aky_agent/internal/app"
	"github.com/aky/aky_agent/internal/http/router"
	"github.com/joho/godotenv"
)

func main() {
	_ = godotenv.Load()

	a := app.New()
	r := router.New(a)

	if err := r.Run(":8080"); err != nil {
		panic(err)
	}
}
