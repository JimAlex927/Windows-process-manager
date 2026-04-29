package main

import (
	"flag"
	"log"

	"wpm/internal/gui"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:17632", "GUI listen address")
	noOpen := flag.Bool("no-open", false, "do not open the browser automatically")
	flag.Parse()

	if err := gui.Run(*addr, !*noOpen); err != nil {
		log.Fatal(err)
	}
}
