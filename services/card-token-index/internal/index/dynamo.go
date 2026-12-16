package index

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	ddbtypes "github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/redis/go-redis/v9"

	"github.com/arunap2509/payment-security-system/services/card-token-index/internal/constants"
)

// Entry represents a Zero-PII card_token -> account_token mapping in CardTokenIndex.
type Entry struct {
	CardToken    string
	AccountToken string
	HomeRegion   string
}

// Store persists card_token mappings.
type Store interface {
	Register(ctx context.Context, entry Entry) error
}

// DynamoAPI abstracts the DynamoDB PutItem call.
type DynamoAPI interface {
	PutItem(ctx context.Context, params *dynamodb.PutItemInput, optFns ...func(*dynamodb.Options)) (*dynamodb.PutItemOutput, error)
}

// CacheWarmer optionally warms Redis with newly registered card_token mappings.
type CacheWarmer interface {
	SetMapping(ctx context.Context, cardToken, accountToken, homeRegion string)
}

// RedisWarmer writes best-effort cti:<card_token> entries into Redis.
type RedisWarmer struct {
	client *redis.Client
}

// NewRedisWarmer constructs a RedisWarmer.
func NewRedisWarmer(client *redis.Client) *RedisWarmer {
	return &RedisWarmer{client: client}
}

// SetMapping stores "<account_token>|<home_region>" in Redis with DefaultCacheTTL.
func (w *RedisWarmer) SetMapping(ctx context.Context, cardToken, accountToken, homeRegion string) {
	if w == nil || w.client == nil {
		return
	}
	_ = w.client.Set(ctx, constants.RedisPrefixCardToken+cardToken, accountToken+"|"+homeRegion, constants.DefaultCacheTTL).Err()
}

// DynamoStore writes CardTokenIndex items to DynamoDB and optionally warms Redis.
type DynamoStore struct {
	ddb   DynamoAPI
	cache CacheWarmer
}

// NewDynamoStore constructs a DynamoStore.
func NewDynamoStore(ddb DynamoAPI, cache CacheWarmer) *DynamoStore {
	return &DynamoStore{ddb: ddb, cache: cache}
}

// Register persists the card_token -> account_token item in DynamoDB and warms Redis.
func (s *DynamoStore) Register(ctx context.Context, entry Entry) error {
	ddbCtx, cancel := context.WithTimeout(ctx, constants.DefaultDynamoLimit)
	defer cancel()

	_, err := s.ddb.PutItem(ddbCtx, &dynamodb.PutItemInput{
		TableName: aws.String(constants.TableCardTokenIndex),
		Item: map[string]ddbtypes.AttributeValue{
			constants.AttrCardToken:    &ddbtypes.AttributeValueMemberS{Value: entry.CardToken},
			constants.AttrAccountToken: &ddbtypes.AttributeValueMemberS{Value: entry.AccountToken},
			constants.AttrHomeRegion:   &ddbtypes.AttributeValueMemberS{Value: entry.HomeRegion},
		},
	})
	if err != nil {
		return fmt.Errorf("dynamodb put CardTokenIndex: %w", err)
	}

	if s.cache != nil {
		s.cache.SetMapping(ctx, entry.CardToken, entry.AccountToken, entry.HomeRegion)
	}
	return nil
}
