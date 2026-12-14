package ai

import "context"

// Fake is a deterministic in-process provider for tests and offline use. Zero
// value fields fall back to a fixed JSON object and a successful stop, so it
// never touches the network or the clock.
type Fake struct {
	ProviderName string
	ModelName    string
	Text         string
	StopReason   StopReason
	Usage        Usage
	Gate         <-chan struct{}
	Err          error
}

func NewFake() *Fake {
	return &Fake{ProviderName: "fake", ModelName: "fake-deterministic-v1", Text: `{"ok":true}`, StopReason: StopEnd}
}

func (f *Fake) Name() string {
	if f.ProviderName == "" {
		return "fake"
	}
	return f.ProviderName
}

func (f *Fake) Model() string {
	if f.ModelName == "" {
		return "fake-deterministic-v1"
	}
	return f.ModelName
}

func (f *Fake) Complete(ctx context.Context, request Request) (Response, error) {
	if err := request.Validate(); err != nil {
		return Response{}, err
	}
	if f.Gate != nil {
		select {
		case <-f.Gate:
		case <-ctx.Done():
			return Response{}, transportError(f.Name(), ctx, ctx.Err())
		}
	}
	if err := ctx.Err(); err != nil {
		return Response{}, transportError(f.Name(), ctx, err)
	}
	if f.Err != nil {
		return Response{}, f.Err
	}
	text := f.Text
	if text == "" {
		text = `{"ok":true}`
	}
	stop := f.StopReason
	if stop == "" {
		stop = StopEnd
	}
	return Response{Text: text, Provider: f.Name(), Model: f.Model(), Usage: f.Usage, StopReason: stop}, nil
}
