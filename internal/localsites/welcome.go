package localsites

import (
	"context"
	"errors"
	"net/http"
	"time"
)

// WelcomeName is the address that proves setup worked. Projects can't take it.
const WelcomeName = "hello"

const welcomeHeader = "X-Local-Sites"

// CheckWelcome opens the welcome address the way a browser would: through the
// system's own name lookup and the default port.
func CheckWelcome(ctx context.Context, domain string) error {
	client := &http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
	for {
		request, err := http.NewRequestWithContext(ctx, "GET", "http://"+WelcomeName+"."+domain+"/", nil)
		if err != nil {
			return err
		}
		if response, err := client.Do(request); err == nil {
			response.Body.Close()
			if response.Header.Get(welcomeHeader) != "" {
				return nil
			}
		}
		select {
		case <-ctx.Done():
			return errors.New("Addresses were set up, but " + WelcomeName + "." + domain + " didn't open. Try again, or restart your computer.")
		case <-time.After(250 * time.Millisecond):
		}
	}
}
