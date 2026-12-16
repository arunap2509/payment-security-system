package index

import (
	"context"
	"errors"
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	ddbtypes "github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

type stubDynamoAPI struct {
	lastInput *dynamodb.PutItemInput
	err       error
}

func (s *stubDynamoAPI) PutItem(_ context.Context, params *dynamodb.PutItemInput, _ ...func(*dynamodb.Options)) (*dynamodb.PutItemOutput, error) {
	s.lastInput = params
	if s.err != nil {
		return nil, s.err
	}
	return &dynamodb.PutItemOutput{}, nil
}

type stubCacheWarmer struct {
	calls int
	key   string
	val   string
}

func (s *stubCacheWarmer) SetMapping(_ context.Context, cardToken, accountToken, homeRegion string) {
	s.calls++
	s.key = cardToken
	s.val = accountToken + "|" + homeRegion
}

func TestDynamoStoreRegister(t *testing.T) {
	t.Run("writes CardTokenIndex item and warms cache", func(t *testing.T) {
		ddb := &stubDynamoAPI{}
		cache := &stubCacheWarmer{}
		store := NewDynamoStore(ddb, cache)

		err := store.Register(context.Background(), Entry{
			CardToken:    "crd_v1_abc",
			AccountToken: "acct_123",
			HomeRegion:   "IN",
		})
		if err != nil {
			t.Fatalf("Register: %v", err)
		}
		if ddb.lastInput == nil || *ddb.lastInput.TableName != "CardTokenIndex" {
			t.Fatalf("expected PutItem into CardTokenIndex")
		}
		gotCard := ddb.lastInput.Item["card_token"].(*ddbtypes.AttributeValueMemberS).Value
		gotAcct := ddb.lastInput.Item["account_token"].(*ddbtypes.AttributeValueMemberS).Value
		if gotCard != "crd_v1_abc" || gotAcct != "acct_123" {
			t.Fatalf("unexpected item attributes: card=%q acct=%q", gotCard, gotAcct)
		}
		if cache.calls != 1 || cache.val != "acct_123|IN" {
			t.Fatalf("expected cache warm call, got calls=%d val=%q", cache.calls, cache.val)
		}
	})

	t.Run("propagates DynamoDB error without warming cache", func(t *testing.T) {
		ddb := &stubDynamoAPI{err: errors.New("ddb unavailable")}
		cache := &stubCacheWarmer{}
		store := NewDynamoStore(ddb, cache)

		if err := store.Register(context.Background(), Entry{
			CardToken:    "crd_v1_abc",
			AccountToken: "acct_123",
			HomeRegion:   "IN",
		}); err == nil {
			t.Fatal("expected error when DynamoDB fails")
		}
		if cache.calls != 0 {
			t.Fatalf("cache must not be warmed on DynamoDB failure")
		}
	})
}
