// Package repository 数据访问层
package repository

import (
	"context"
	"time"

	"github.com/cloudphone/api-gateway/internal/model"
	"github.com/cloudphone/api-gateway/pkg/database"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// TransactionRepository 交易仓储
type TransactionRepository struct {
	collection *mongo.Collection
}

// NewTransactionRepository 创建交易仓储
func NewTransactionRepository(db *database.MongoDB) *TransactionRepository {
	return &TransactionRepository{
		collection: db.Collection(database.CollectionTransactions),
	}
}

// Create 创建交易记录
func (r *TransactionRepository) Create(ctx context.Context, transaction *model.Transaction) error {
	transaction.ID = primitive.NewObjectID()
	transaction.CreatedAt = time.Now()

	_, err := r.collection.InsertOne(ctx, transaction)
	return err
}

// FindByID 根据 ID 查找交易
func (r *TransactionRepository) FindByID(ctx context.Context, id primitive.ObjectID) (*model.Transaction, error) {
	var transaction model.Transaction
	err := r.collection.FindOne(ctx, bson.M{"_id": id}).Decode(&transaction)
	if err != nil {
		return nil, err
	}
	return &transaction, nil
}

// List 列出交易
func (r *TransactionRepository) List(ctx context.Context, filter bson.M, page, pageSize int64) ([]*model.Transaction, int64, error) {
	total, err := r.collection.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}

	opts := options.Find().
		SetSkip((page - 1) * pageSize).
		SetLimit(pageSize).
		SetSort(bson.D{{Key: "created_at", Value: -1}})

	cursor, err := r.collection.Find(ctx, filter, opts)
	if err != nil {
		return nil, 0, err
	}
	defer cursor.Close(ctx)

	var transactions []*model.Transaction
	if err := cursor.All(ctx, &transactions); err != nil {
		return nil, 0, err
	}

	return transactions, total, nil
}

// FindByUserID 查找用户的交易记录
func (r *TransactionRepository) FindByUserID(ctx context.Context, userID primitive.ObjectID, page, pageSize int64) ([]*model.Transaction, int64, error) {
	filter := bson.M{"user_id": userID}
	return r.List(ctx, filter, page, pageSize)
}

// EnsureIndexes 确保账本查询索引（用户账单/用量统计都按 user_id+created_at 走）
func (r *TransactionRepository) EnsureIndexes(ctx context.Context) error {
	_, err := r.collection.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "user_id", Value: 1}, {Key: "created_at", Value: -1}},
		Options: options.Index().SetName("billing_user_time"),
	})
	return err
}

// FindByUserIDFiltered 查找用户的交易记录（支持日期过滤，前端日期筛选用）
func (r *TransactionRepository) FindByUserIDFiltered(ctx context.Context, userID primitive.ObjectID, page, pageSize int64, start, end *time.Time) ([]*model.Transaction, int64, error) {
	filter := bson.M{"user_id": userID}
	if start != nil || end != nil {
		created := bson.M{}
		if start != nil {
			created["$gte"] = *start
		}
		if end != nil {
			created["$lte"] = *end
		}
		filter["created_at"] = created
	}
	return r.List(ctx, filter, page, pageSize)
}

// FindByType 按类型查找交易
func (r *TransactionRepository) FindByType(ctx context.Context, userID primitive.ObjectID, txType string, page, pageSize int64) ([]*model.Transaction, int64, error) {
	filter := bson.M{
		"user_id": userID,
		"type":    txType,
	}
	return r.List(ctx, filter, page, pageSize)
}

// GetBalanceSummary 获取余额汇总
func (r *TransactionRepository) GetBalanceSummary(ctx context.Context, userID primitive.ObjectID) (*model.BalanceSummary, error) {
	pipeline := []bson.M{
		{"$match": bson.M{"user_id": userID}},
		{"$group": bson.M{
			"_id":           nil,
			"total_income":  bson.M{"$sum": bson.M{"$cond": []interface{}{bson.M{"$eq": []string{"$type", model.TransactionTypeIncome}}, "$amount", 0}}},
			"total_expense": bson.M{"$sum": bson.M{"$cond": []interface{}{bson.M{"$eq": []string{"$type", model.TransactionTypeExpense}}, "$amount", 0}}},
		}},
	}

	cursor, err := r.collection.Aggregate(ctx, pipeline)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	summary := &model.BalanceSummary{
		TotalIncome:  0,
		TotalExpense: 0,
	}

	if cursor.Next(ctx) {
		if err := cursor.Decode(summary); err != nil {
			return nil, err
		}
	}

	return summary, nil
}

// GetUsageByPeriod 获取时间段内的使用量
func (r *TransactionRepository) GetUsageByPeriod(ctx context.Context, userID primitive.ObjectID, start, end time.Time) (int64, error) {
	filter := bson.M{
		"user_id": userID,
		"type":    model.TransactionTypeExpense,
		"created_at": bson.M{
			"$gte": start,
			"$lte": end,
		},
	}

	pipeline := []bson.M{
		{"$match": filter},
		{"$group": bson.M{
			"_id":   nil,
			"total": bson.M{"$sum": "$amount"},
		}},
	}

	cursor, err := r.collection.Aggregate(ctx, pipeline)
	if err != nil {
		return 0, err
	}
	defer cursor.Close(ctx)

	var result struct {
		Total int64 `bson:"total"`
	}

	if cursor.Next(ctx) {
		if err := cursor.Decode(&result); err != nil {
			return 0, err
		}
	}

	return result.Total, nil
}

// GetDailyUsage 获取每日使用量
func (r *TransactionRepository) GetDailyUsage(ctx context.Context, userID primitive.ObjectID, days int) ([]*model.DailyUsage, error) {
	startDate := time.Now().AddDate(0, 0, -days)

	pipeline := []bson.M{
		{"$match": bson.M{
			"user_id": userID,
			"type":    model.TransactionTypeExpense,
			"created_at": bson.M{
				"$gte": startDate,
			},
		}},
		{"$group": bson.M{
			"_id":   bson.M{"$dateToString": bson.M{"format": "%Y-%m-%d", "date": "$created_at"}},
			"usage": bson.M{"$sum": "$amount"},
		}},
		{"$sort": bson.M{"_id": 1}},
	}

	cursor, err := r.collection.Aggregate(ctx, pipeline)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	var results []*model.DailyUsage
	if err := cursor.All(ctx, &results); err != nil {
		return nil, err
	}

	return results, nil
}

// GetBillingOverview 获取计费概览（管理员用）
func (r *TransactionRepository) GetBillingOverview(ctx context.Context) (*model.BillingOverview, error) {
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	thisMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())

	pipeline := []bson.M{
		{"$facet": bson.M{
			"today_income": []bson.M{
				{"$match": bson.M{
					"type":       model.TransactionTypeIncome,
					"created_at": bson.M{"$gte": today},
				}},
				{"$group": bson.M{"_id": nil, "total": bson.M{"$sum": "$amount"}}},
			},
			"today_expense": []bson.M{
				{"$match": bson.M{
					"type":       model.TransactionTypeExpense,
					"created_at": bson.M{"$gte": today},
				}},
				{"$group": bson.M{"_id": nil, "total": bson.M{"$sum": "$amount"}}},
			},
			"month_income": []bson.M{
				{"$match": bson.M{
					"type":       model.TransactionTypeIncome,
					"created_at": bson.M{"$gte": thisMonth},
				}},
				{"$group": bson.M{"_id": nil, "total": bson.M{"$sum": "$amount"}}},
			},
			"month_expense": []bson.M{
				{"$match": bson.M{
					"type":       model.TransactionTypeExpense,
					"created_at": bson.M{"$gte": thisMonth},
				}},
				{"$group": bson.M{"_id": nil, "total": bson.M{"$sum": "$amount"}}},
			},
			"total_transactions": []bson.M{
				{"$count": "count"},
			},
		}},
	}

	cursor, err := r.collection.Aggregate(ctx, pipeline)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	overview := &model.BillingOverview{}

	if cursor.Next(ctx) {
		var result struct {
			TodayIncome       []struct{ Total int64 } `bson:"today_income"`
			TodayExpense      []struct{ Total int64 } `bson:"today_expense"`
			MonthIncome       []struct{ Total int64 } `bson:"month_income"`
			MonthExpense      []struct{ Total int64 } `bson:"month_expense"`
			TotalTransactions []struct{ Count int64 } `bson:"total_transactions"`
		}

		if err := cursor.Decode(&result); err != nil {
			return nil, err
		}

		if len(result.TodayIncome) > 0 {
			overview.TodayIncome = result.TodayIncome[0].Total
		}
		if len(result.TodayExpense) > 0 {
			overview.TodayExpense = result.TodayExpense[0].Total
		}
		if len(result.MonthIncome) > 0 {
			overview.MonthIncome = result.MonthIncome[0].Total
		}
		if len(result.MonthExpense) > 0 {
			overview.MonthExpense = result.MonthExpense[0].Total
		}
		if len(result.TotalTransactions) > 0 {
			overview.TotalTransactions = result.TotalTransactions[0].Count
		}
	}

	return overview, nil
}

// CountByUserID 统计用户交易数量
func (r *TransactionRepository) CountByUserID(ctx context.Context, userID primitive.ObjectID) (int64, error) {
	return r.collection.CountDocuments(ctx, bson.M{"user_id": userID})
}

// DeleteByUserID 删除用户的所有交易记录
func (r *TransactionRepository) DeleteByUserID(ctx context.Context, userID primitive.ObjectID) error {
	_, err := r.collection.DeleteMany(ctx, bson.M{"user_id": userID})
	return err
}
