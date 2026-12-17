package main

import (
	"log"
	"sonex/internal/app"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
)

func main() {
	a := app.New()

	mygo.App.SetName("Sonex")
	mygo.Use(updater.Plugin)
	mygo.App.WhenReady(func() {
		if err := a.Start(); err != nil {
			log.Fatal(err)
		}
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}

	a.Shutdown()
	a.Wait()
}
