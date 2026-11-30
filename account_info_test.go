package neverbounce_test

import (
	"context"
	"math"
	"net/http"
	"reflect"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mrz1836/go-neverbounce"
	"github.com/mrz1836/go-neverbounce/internal/testutil"
)

// acGetInfo reads the account: the call the account tests make through
// callOnce.
func acGetInfo(ctx context.Context, c *neverbounce.Client) (*neverbounce.AccountInfoResult, error) {
	return c.AccountInfo(ctx, neverbounce.AccountInfoRequest{})
}

// acAnswer returns an account/info success answer with the members extra
// appended.
func acAnswer(extra string) string { return `{"status":"success"` + extra + `}` }

// acFailure returns the CallError of an account/info answer, received with
// HTTP 200, that fails to decode with kind at field.
func acFailure(kind neverbounce.FailureKind, field string) wantCall {
	return wantCall{Kind: kind, Op: neverbounce.OpAccountInfo, Status: http.StatusOK, Field: field}
}

// acCounter is one counter of an account/info answer: the object it belongs
// to, its member name, and where the result keeps it.
type acCounter struct {
	object string
	name   string
	get    func(*neverbounce.AccountInfoResult) *int64
}

// acCounters returns the eight documented counters, in the documentation's
// order.
func acCounters() []acCounter {
	return []acCounter{
		{"credits_info", "paid_credits_used", func(r *neverbounce.AccountInfoResult) *int64 { return r.CreditsInfo.PaidCreditsUsed }},
		{"credits_info", "free_credits_used", func(r *neverbounce.AccountInfoResult) *int64 { return r.CreditsInfo.FreeCreditsUsed }},
		{"credits_info", "paid_credits_remaining", func(r *neverbounce.AccountInfoResult) *int64 {
			return r.CreditsInfo.PaidCreditsRemaining
		}},
		{"credits_info", "free_credits_remaining", func(r *neverbounce.AccountInfoResult) *int64 {
			return r.CreditsInfo.FreeCreditsRemaining
		}},
		{"job_counts", "completed", func(r *neverbounce.AccountInfoResult) *int64 { return r.JobCounts.Completed }},
		{"job_counts", "under_review", func(r *neverbounce.AccountInfoResult) *int64 { return r.JobCounts.UnderReview }},
		{"job_counts", "queued", func(r *neverbounce.AccountInfoResult) *int64 { return r.JobCounts.Queued }},
		{"job_counts", "processing", func(r *neverbounce.AccountInfoResult) *int64 { return r.JobCounts.Processing }},
	}
}

func TestAccountInfoDecodesFixture(t *testing.T) {
	c, s := newScriptClient(t, testutil.Step{Body: string(testutil.Fixture(t, "synthetic/account_info.json"))})
	info, err := c.AccountInfo(t.Context(), neverbounce.AccountInfoRequest{})
	require.NoError(t, err)
	assert.Equal(t, &neverbounce.AccountInfoResult{
		CreditsInfo: neverbounce.CreditsInfo{
			PaidCreditsUsed: new(int64(1250)), FreeCreditsUsed: new(int64(40)),
			PaidCreditsRemaining: new(int64(8750)), FreeCreditsRemaining: new(int64(960)),
		},
		JobCounts: neverbounce.JobCounts{
			Completed: new(int64(12)), UnderReview: new(int64(1)), Queued: new(int64(2)), Processing: new(int64(3)),
		},
		ExecutionTime: new(int64(47)),
	}, info)

	// The request is the key alone, POSTed like every other operation.
	r := testutil.OnlyRequest(t, s)
	assertWireRequest(t, r, pathAccount, mediaJSON)
	assertBody(t, keyMember+`}`, r.Body)

	// A JSON round trip keeps the answer.
	assertRoundTrip(t, info, `{"credits_info":{"paid_credits_used":1250,"free_credits_used":40,`+
		`"paid_credits_remaining":8750,"free_credits_remaining":960},"job_counts":{"completed":12,`+
		`"under_review":1,"queued":2,"processing":3},"execution_time":47}`)
}

// TestAccountInfoRequestHasNoFields pins the request: account/info takes only
// the key, so the struct exists for later fields and sends nothing itself.
func TestAccountInfoRequestHasNoFields(t *testing.T) {
	assert.Zero(t, reflect.TypeFor[neverbounce.AccountInfoRequest]().NumField())
}

// TestAccountInfoChecksTheKey reads a refused key as ErrUnauthorized after one
// attempt, the free credential check a caller makes before anything paid.
func TestAccountInfoChecksTheKey(t *testing.T) {
	for _, status := range []neverbounce.APIStatus{neverbounce.APIStatusAuthFailure, neverbounce.APIStatusBadReferrer} {
		t.Run(string(status), func(t *testing.T) {
			_, err := callOnce(t, pathAccount, `{"status":"`+string(status)+`","message":"Invalid API key"}`, acGetInfo)
			require.ErrorIs(t, err, neverbounce.ErrUnauthorized)
			assertCallError(t, err, wantCall{
				Kind: neverbounce.FailureUnauthorized, Op: neverbounce.OpAccountInfo, Status: http.StatusOK, API: status,
			})
		})
	}
}

func TestAccountInfoObjectsPresence(t *testing.T) {
	for _, extra := range []string{
		``, `,"credits_info":null,"job_counts":null`, `,"credits_info":{},"job_counts":{}`,
		`,"Credits_Info":{"paid_credits_used":4},"JOB_COUNTS":{"completed":4}`,
		`,"credits_info":{"Paid_Credits_Used":4},"job_counts":{"Completed":4}`,
		`,"credits_info":{"credits":4,"monthly_api_usage":5},"job_counts":{"failed":4}`,
	} {
		t.Run("unreported "+extra, func(t *testing.T) {
			info, err := callOnce(t, pathAccount, acAnswer(extra), acGetInfo)
			require.NoError(t, err)
			assert.Equal(t, &neverbounce.AccountInfoResult{}, info)
		})
	}

	t.Run("every member mapped to its own field", func(t *testing.T) {
		info, err := callOnce(t, pathAccount, acAnswer(`,"credits_info":{"paid_credits_used":1,"free_credits_used":2,`+
			`"paid_credits_remaining":3,"free_credits_remaining":4,"other":9},"job_counts":{"completed":5,`+
			`"under_review":6,"queued":7,"processing":8,"other":9}`), acGetInfo)
		require.NoError(t, err)
		assert.Equal(t, &neverbounce.AccountInfoResult{
			CreditsInfo: neverbounce.CreditsInfo{
				PaidCreditsUsed: new(int64(1)), FreeCreditsUsed: new(int64(2)),
				PaidCreditsRemaining: new(int64(3)), FreeCreditsRemaining: new(int64(4)),
			},
			JobCounts: neverbounce.JobCounts{
				Completed: new(int64(5)), UnderReview: new(int64(6)), Queued: new(int64(7)), Processing: new(int64(8)),
			},
		}, info)
	})

	for _, object := range []string{"credits_info", "job_counts"} {
		for _, bad := range []string{`[]`, `5`, `"5"`, `true`} {
			t.Run(object+" "+bad, func(t *testing.T) {
				_, err := callOnce(t, pathAccount, acAnswer(`,"`+object+`":`+bad), acGetInfo)
				assertCallError(t, err, acFailure(neverbounce.FailureMalformedResponse, object))
			})
		}
	}
}

func TestAccountInfoCounters(t *testing.T) {
	counters := acCounters()
	for _, m := range counters {
		t.Run(m.name+" reported as zero, the rest absent", func(t *testing.T) {
			info, err := callOnce(t, pathAccount, acAnswer(`,"`+m.object+`":{"`+m.name+`":0}`), acGetInfo)
			require.NoError(t, err)
			require.NotNil(t, m.get(info), "zero is reported, not conflated with absent")
			assert.Equal(t, int64(0), *m.get(info))
			for _, other := range counters {
				if other.name != m.name {
					assert.Nil(t, other.get(info), other.name)
				}
			}
		})
		t.Run(m.name+" null", func(t *testing.T) {
			info, err := callOnce(t, pathAccount, acAnswer(`,"`+m.object+`":{"`+m.name+`":null}`), acGetInfo)
			require.NoError(t, err)
			assert.Nil(t, m.get(info))
		})
		t.Run(m.name+" largest count", func(t *testing.T) {
			info, err := callOnce(t, pathAccount, acAnswer(`,"`+m.object+`":{"`+m.name+`":9223372036854775807}`), acGetInfo)
			require.NoError(t, err)
			assert.Equal(t, new(int64(math.MaxInt64)), m.get(info))
		})
		t.Run(m.name+" negative zero is zero", func(t *testing.T) {
			info, err := callOnce(t, pathAccount, acAnswer(`,"`+m.object+`":{"`+m.name+`":-0}`), acGetInfo)
			require.NoError(t, err)
			assert.Equal(t, new(int64(0)), m.get(info))
		})
		for _, bad := range []string{`"5"`, `1.5`, `-1`, `1e3`, `true`, `[]`, `{}`, `9223372036854775808`} {
			t.Run(m.name+" "+bad, func(t *testing.T) {
				_, err := callOnce(t, pathAccount, acAnswer(`,"`+m.object+`":{"`+m.name+`":`+bad+`}`), acGetInfo)
				assertCallError(t, err, acFailure(neverbounce.FailureMalformedResponse, m.object+"."+m.name))
			})
		}
	}
}

// TestAccountInfoIgnoresUndocumentedMembers reads members the v4.2 reference
// does not document for account/info, such as a billing type, a flat credit
// count or monthly usage, which other provider pages and older versions show:
// they are never decoded or guessed at, and never fail the call.
func TestAccountInfoIgnoresUndocumentedMembers(t *testing.T) {
	info, err := callOnce(t, pathAccount, acAnswer(`,"billing_type":"default","subscription_type":"pay_as_you_go",`+
		`"credits":12345,"monthly_api_usage":{"limit":10},"credits_info":{"free_credits_remaining":7},`+
		`"job_counts":{"queued":1}`), acGetInfo)
	require.NoError(t, err)
	assert.Equal(t, &neverbounce.AccountInfoResult{
		CreditsInfo: neverbounce.CreditsInfo{FreeCreditsRemaining: new(int64(7))},
		JobCounts:   neverbounce.JobCounts{Queued: new(int64(1))},
	}, info)
}

// TestAccountInfoExecutionTimeIsMetadata proves that an unusable
// execution_time is dropped and never fails the call.
func TestAccountInfoExecutionTimeIsMetadata(t *testing.T) {
	tests := []struct {
		raw  string
		want *int64
	}{
		{`0`, new(int64(0))},
		{`896`, new(int64(896))},
		{`null`, nil},
		{`-1`, nil},
		{`1.5`, nil},
		{`"896"`, nil},
		{`{}`, nil},
	}
	for _, tt := range tests {
		t.Run(tt.raw, func(t *testing.T) {
			info, err := callOnce(t, pathAccount, acAnswer(`,"execution_time":`+tt.raw), acGetInfo)
			require.NoError(t, err)
			assert.Equal(t, tt.want, info.ExecutionTime)
		})
	}
}
