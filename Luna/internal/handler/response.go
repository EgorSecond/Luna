package handler

import "github.com/gin-gonic/gin"

// Response is the envelope for every API reply.
//
//	Success: { "data": <payload>, "error": null }
//	Failure: { "data": null,     "error": "<message>" }
type Response struct {
	Data  any     `json:"data"`
	Error *string `json:"error"`
}

// Success writes an HTTP status code and a JSON envelope with the given data.
func Success(c *gin.Context, code int, data any) {
	c.JSON(code, Response{Data: data, Error: nil})
}

// Error writes an HTTP error status and a JSON envelope with the error message.
func Error(c *gin.Context, code int, msg string) {
	c.JSON(code, Response{Data: nil, Error: &msg})
}
