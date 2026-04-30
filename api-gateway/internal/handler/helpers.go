package handler

import (
	"strconv"

	"github.com/cloudphone/api-gateway/pkg/response"
	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

func parseObjectIDParam(c *gin.Context, paramName string) (primitive.ObjectID, bool) {
	id, err := primitive.ObjectIDFromHex(c.Param(paramName))
	if err != nil {
		response.BadRequest(c, "无效的 ID")
		return primitive.NilObjectID, false
	}
	return id, true
}

func parseObjectIDList(idStrs []string) []primitive.ObjectID {
	ids := make([]primitive.ObjectID, 0, len(idStrs))
	for _, idStr := range idStrs {
		if id, err := primitive.ObjectIDFromHex(idStr); err == nil {
			ids = append(ids, id)
		}
	}
	return ids
}

func setDefaultPagination(page, pageSize *int) {
	if *page == 0 {
		*page = 1
	}
	if *pageSize == 0 {
		*pageSize = 20
	}
}

func getIntQuery(c *gin.Context, key string, defaultVal int) int {
	val := c.Query(key)
	if val == "" {
		return defaultVal
	}
	n, err := strconv.Atoi(val)
	if err != nil {
		return defaultVal
	}
	return n
}
