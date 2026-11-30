package neverbounce

import "context"

// AccountInfoRequest is one account/info call. It has no fields today: the
// call sends only the API key. It exists so that fields the provider adds
// later can be added without breaking callers.
type AccountInfoRequest struct{}

// JobCounts is the account's "job_counts": how many of its jobs are in each
// stage, as the provider counted them for this answer. A nil field was not
// reported; a pointer to 0 was reported as zero. The SDK does not interpret
// them.
type JobCounts struct {
	// Completed counts the account's completed jobs.
	Completed *int64 `json:"completed,omitempty"`

	// UnderReview counts the jobs in the provider's manual review.
	UnderReview *int64 `json:"under_review,omitempty"`

	// Queued counts the jobs waiting for capacity.
	Queued *int64 `json:"queued,omitempty"`

	// Processing counts the jobs being processed.
	Processing *int64 `json:"processing,omitempty"`
}

// AccountInfoResult is the provider's answer to account/info: the account's
// credit counters and job counts. Every member is optional: an unreported
// object is the zero value, and each counter in it is nil.
//
// It survives a JSON round trip through encoding/json unchanged, under the
// provider's snake_case names. Unmarshaling a raw provider body into it skips
// every check the SDK makes.
type AccountInfoResult struct {
	// CreditsInfo is the account's credit counters ("credits_info"): the paid
	// and free credits used and remaining.
	CreditsInfo CreditsInfo `json:"credits_info,omitzero"`

	// JobCounts is the account's job counts ("job_counts").
	JobCounts JobCounts `json:"job_counts,omitzero"`

	// ExecutionTime is the provider's execution_time, when it is an integer of
	// at least 0. Its units are undocumented.
	ExecutionTime *int64 `json:"execution_time,omitempty"`
}

// Members of an account/info answer after the envelope, by index into
// accountInfoNames.
const (
	accountCreditsInfo = envFirst + iota
	accountJobCounts
)

// accountInfoNames returns the member names an account/info answer is read
// against.
func accountInfoNames() []string { return envelopeNames("credits_info", "job_counts") }

// AccountInfo reads the account's credit counters and job counts: POST
// https://api.neverbounce.com/v4.2/account/info.
//
// Free and read-only: it bills no credit and changes nothing, so it can check
// that the API key works before anything paid is called. It makes exactly one
// attempt and never retries. The counters are the provider's at the time of
// the answer; the SDK never caches or refreshes them.
//
// Errors are a *ValidationError (nothing sent) or a *CallError.
func (c *Client) AccountInfo(ctx context.Context, _ AccountInfoRequest) (*AccountInfoResult, error) {
	if err := c.prepare(ctx); err != nil {
		return nil, err
	}
	b, err := c.newRequestBody(1).finish(maxSmallRequestBytes)
	if err != nil {
		return nil, err
	}
	obj, cerr := c.call(ctx, OpAccountInfo, b, accountInfoNames())
	if cerr != nil {
		return nil, cerr
	}
	info, derr := decodeAccountInfo(&obj)
	if derr != nil {
		return nil, derr.callError(OpAccountInfo)
	}
	return info, nil
}

// decodeAccountInfo decodes an account/info success envelope.
func decodeAccountInfo(o *object) (*AccountInfoResult, *decodeError) {
	credits, derr := decodeCredits(o.fields[accountCreditsInfo])
	if derr != nil {
		return nil, derr
	}
	jobs, derr := decodeJobCounts(o.fields[accountJobCounts])
	if derr != nil {
		return nil, derr
	}
	return &AccountInfoResult{
		CreditsInfo:   credits,
		JobCounts:     jobs,
		ExecutionTime: executionTime(o.fields[envExecutionTime]),
	}, nil
}

// decodeJobCounts decodes the optional "job_counts" object.
func decodeJobCounts(raw []byte) (JobCounts, *decodeError) {
	const field = "job_counts"
	var jc JobCounts
	switch {
	case isNull(raw):
		return jc, nil
	case raw[0] != '{':
		return jc, wrongType(field)
	}
	slots := [...]slot[*int64]{
		{"completed", &jc.Completed},
		{"under_review", &jc.UnderReview},
		{"queued", &jc.Queued},
		{"processing", &jc.Processing},
	}
	if i, derr := decodeSlots(raw, slots[:], decodeCount); derr != nil {
		derr.field = field + "." + slots[i].name
		return JobCounts{}, derr
	}
	return jc, nil
}
