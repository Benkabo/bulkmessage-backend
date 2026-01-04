package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
)

type MessageRequest struct {
	SenderID          string   `json:"senderId" binding:"required"`
	MessageType       string   `json:"messageType" binding:"required"`
	Message           string   `json:"message" binding:"required"`
	Contacts          []string `json:"contacts" binding:"required"`
	DeliveryReportURL string   `json:"deliveryReportUrl"`
}

type MessageResponse struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

type KilakonaResponse struct {
	Status  string `json:"status"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

func main() {
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found! Using enviroment variables")
	}

	r := gin.Default()

	config := cors.DefaultConfig()
	config.AllowAllOrigins = true
	config.AllowMethods = []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"}
	config.AllowHeaders = []string{"Origin", "Content-Type", "Accept", "Authorization"}

	r.Use(cors.New(config))

	// Routes
	r.GET("/api/health", healthCheck)
	r.POST("/api/send-bulk-message", sendBulkMessage)
	r.GET("/api/get-sms-balance", checkSmsBalance)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	fmt.Printf("Server running on port %s\n", port)

	err := r.Run(":" + port)

	if err != nil {
		fmt.Printf("Failed to run server on port %s", port)
	}
}

func healthCheck(ctx *gin.Context) {
	ctx.JSON(http.StatusOK, MessageResponse{
		Success: true,
		Message: "Api is running",
	})
}

func sendBulkMessage(ctx *gin.Context) {
	var req MessageRequest

	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, MessageResponse{
			Success: false,
			Message: "Invalid request: " + err.Error(),
		})
		return
	}

	// Validate contacts
	if len(req.Contacts) == 0 {
		ctx.JSON(http.StatusBadRequest, MessageResponse{
			Success: false,
			Message: "At least one contact is required",
		})
		return
	}

	// Get api keys from enviroment variables
	apiKey := os.Getenv("KILAKONA_API_KEY")
	apiSecret := os.Getenv("KILAKONA_API_SECRET")

	if apiKey == "" || apiSecret == "" {
		ctx.JSON(http.StatusInternalServerError, MessageResponse{
			Success: false,
			Message: "API credentials not configured",
		})
		return
	}

	// Prepare payload for Kilakona API
	contactStr := strings.Join(req.Contacts, ",")
	payload := map[string]string{
		"senderId":    req.SenderID,
		"messageType": req.MessageType,
		"message":     req.Message,
		"contacts":    contactStr,
	}

	if req.DeliveryReportURL != "" {
		payload["deliveryReportUrl"] = req.DeliveryReportURL
	}

	jsonData, err := json.Marshal(payload)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, MessageResponse{
			Success: false,
			Message: "Error preparing request: " + err.Error(),
		})
		return
	}

	// Send request to Kilakona API
	url := "https://messaging.kilakona.co.tz/api/v1/vendor/message/send"
	httpReq, err := http.NewRequest("POST", url, bytes.NewBuffer(jsonData))
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, MessageResponse{
			Success: false,
			Message: "Error creating request" + err.Error(),
		})

		return
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("api_key", apiKey)
	httpReq.Header.Set("api_secret", apiSecret)

	client := &http.Client{
		Timeout: 30 * time.Second,
	}

	resp, err := client.Do(httpReq)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, MessageResponse{
			Success: false,
			Message: "Error sending request" + err.Error(),
		})
		return
	}

	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, MessageResponse{
			Success: false,
			Message: "Error reading response" + err.Error(),
		})
		return
	}

	var kilakonaResp KilakonaResponse
	if err := json.Unmarshal(body, &kilakonaResp); err != nil {
		ctx.JSON(http.StatusOK, MessageResponse{
			Success: resp.StatusCode == 200,
			Message: string(body),
		})
		return
	}

	if resp.StatusCode == 200 {
		ctx.JSON(http.StatusOK, MessageResponse{
			Success: true,
			Message: "Message sent successfully",
			Data: map[string]any{
				"totalContacts": len(req.Contacts),
				"response":      kilakonaResp,
			},
		})
	} else {
		ctx.JSON(resp.StatusCode, MessageResponse{
			Success: false,
			Message: kilakonaResp.Message,
			Data:    kilakonaResp.Data,
		})
	}

}

func checkSmsBalance(ctx *gin.Context) {
	url := "https://messaging.kilakona.co.tz/api/v1/vendor/message/balance"

	// Get api keys from enviroment variables
	apiKey := os.Getenv("KILAKONA_API_KEY")
	apiSecret := os.Getenv("KILAKONA_API_SECRET")

	if apiKey == "" || apiSecret == "" {
		ctx.JSON(http.StatusInternalServerError, MessageResponse{
			Success: false,
			Message: "API credentials not configured",
		})
		return
	}

	httpReq, err := http.NewRequest("GET", url, nil)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, MessageResponse{
			Success: false,
			Message: "Error fetching request" + err.Error(),
		})
		return
	}

	httpReq.Header.Set("api_key", apiKey)
	httpReq.Header.Set("api_secret", apiSecret)

	client := &http.Client{
		Timeout: 30 * time.Second,
	}
	resp, err := client.Do(httpReq)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, MessageResponse{
			Success: false,
			Message: "Erroe reading response" + err.Error(),
		})
		return
	}

	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, MessageResponse{
			Success: false,
			Message: "Erroe reading response body" + err.Error(),
		})
		return
	}

	var kilakonaResponse KilakonaResponse
	if err := json.Unmarshal(body, &kilakonaResponse); err != nil {
		ctx.JSON(http.StatusOK, MessageResponse{
			Success: resp.StatusCode == 200,
			Message: string(body),
		})
		return
	}

	if resp.StatusCode == 200 {
		ctx.JSON(http.StatusOK, MessageResponse{
			Success: true,
			Message: "Fetched Remaining Messages Successfully",
			Data:    kilakonaResponse,
		})
	} else {
		ctx.JSON(resp.StatusCode, MessageResponse{
			Success: false,
			Message: kilakonaResponse.Message,
			Data:    kilakonaResponse.Data,
		})
	}

}
