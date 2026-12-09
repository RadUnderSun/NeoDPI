package main

import (
	"neodpi/internal/app"
	"neodpi/internal/logging"
)

func main() {
	logging.Setup()
	app.Run()
}