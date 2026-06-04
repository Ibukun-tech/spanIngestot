package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/Ibukun-tech/spanIngestor/internal/controller"
	"github.com/Ibukun-tech/spanIngestor/internal/service"
	"github.com/Ibukun-tech/spanIngestor/internal/worker"
)

// func helloHandler(w http.ResponseWriter, r *http.Request) {
// if r.Method == http.MethodPost {
// 	bodyBytes, err := io.ReadAll(r.Body)
// 	if err != nil {
// 		http.Error(w, "Failed to read body", http.StatusInternalServerError)
// 		return
// 	}

// 	// 2. IMPORTANT: Always close the body to free up network resources
// 	defer r.Body.Close()

// 	// 3. Convert []byte to string
// 	bodyString := string(bodyBytes)

//		// 4. Print to os.Stdout (the terminal)
//		fmt.Fprintln(os.Stdout, "Received Body:")
//		fmt.Fprintln(os.Stdout, bodyString)
//	}
//
//		fmt.Fprintln(w, "Hello, world!")
//	}
func main() {
	fmt.Println("Starrting")
	window := time.Duration(30) * time.Minute
	t := service.NewServiceStore(window)
	numWorkers := 2
	bufferSize := 1000

	p := worker.NewPool(t, numWorkers, bufferSize, 30*time.Second)
	mux := http.NewServeMux()
	ser := controller.NewControl(t, p)
	mux.HandleFunc("/spans", ser.HandleIngest)
	mux.HandleFunc("/traces", ser.HandleTraces)
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		data := map[string]string{"status": "ok"}
		w.Header().Set("Content-Type", "application/json")

		// 2. Use json.NewEncoder to write directly to the ResponseWriter
		err := json.NewEncoder(w).Encode(data)
		if err != nil {
			http.Error(w, "Failed to encode response", http.StatusInternalServerError)
			return
		}
		fmt.Fprintln(w)
	})
	s := http.Server{
		Addr:           ":8080",
		Handler:        mux,
		ReadTimeout:    10 * time.Second,
		WriteTimeout:   10 * time.Second,
		MaxHeaderBytes: 1 << 20,
	}
	ctx, cancel := signal.NotifyContext(
		context.Background(),
		syscall.SIGINT,
		syscall.SIGTERM,
	)
	defer cancel()
	go p.Start(ctx)

	go func() {
		log.Printf("server: listening on :%s", s.Addr)
		if err := s.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server: fatal error: %v", err)
		}
	}()

	// block until signal received
	<-ctx.Done()
}
