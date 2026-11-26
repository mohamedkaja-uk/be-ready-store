package main_test

import (
	"testing"

	authservice "github.com/rare-goods-uk/auth-service"
)

func TestNormalizeAndValidateEmail(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		wantEmail string
		wantErr   bool
	}{
		{
			name:      "trims and lowercases valid email",
			input:     "  Customer.UK@Rare-Goods.Example.CO.UK \n",
			wantEmail: "customer.uk@rare-goods.example.co.uk",
			wantErr:   false,
		},
		{
			name:    "rejects missing @",
			input:   "not-an-email",
			wantErr: true,
		},
		{
			name:    "rejects display name format",
			input:   "Buyer <buyer@example.com>",
			wantErr: true,
		},
		{
			name:    "rejects domain without dot",
			input:   "user@localhost",
			wantErr: true,
		},
		{
			name:    "rejects empty input",
			input:   "   ",
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := authservice.NormalizeAndValidateEmail(tc.input)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error for %q, got %q", tc.input, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error for %q: %v", tc.input, err)
			}
			if got != tc.wantEmail {
				t.Fatalf("got %q, want %q", got, tc.wantEmail)
			}
		})
	}
}