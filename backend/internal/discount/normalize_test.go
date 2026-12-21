package discount

import "testing"

func TestNormalizeEmail(t *testing.T) {
	ok := []struct{ in, want string }{
		{"Budi@Example.com", "budi@example.com"},
		{"  budi@example.com  ", "budi@example.com"},
		{"BUDI.SANTOSO@Example.COM", "budi.santoso@example.com"},
		{"b.u.d.i@gmail.com", "budi@gmail.com"},
		{"budi+promo@gmail.com", "budi@gmail.com"},
		{"b.u.d.i+a+b@gmail.com", "budi@gmail.com"},
		{"Budi@GMAIL.com", "budi@gmail.com"},
		{"budi@googlemail.com", "budi@gmail.com"},
		{"b.udi+x@GoogleMail.com", "budi@gmail.com"},
		{"budi.s+promo@yahoo.com", "budi.s+promo@yahoo.com"},
		{"budi.s@corp.co.id", "budi.s@corp.co.id"},
		{"a@gmail.com", "a@gmail.com"},
		{"x.y@notgmail.com", "x.y@notgmail.com"},
		{"x.y@gmail.com.evil.id", "x.y@gmail.com.evil.id"},
		{"+tag@example.com", "+tag@example.com"},
	}
	for _, c := range ok {
		t.Run("[DSC-04][CHK-03] "+c.in, func(t *testing.T) {
			got, err := NormalizeEmail(c.in)
			if err != nil || got != c.want {
				t.Fatalf("NormalizeEmail(%q) = %q, %v; want %q", c.in, got, err, c.want)
			}
		})
	}
	bad := []string{"", "   ", "budi", "budi@", "@example.com", "a@b@c.com", "bu di@example.com", "budi@example", ".+@gmail.com", "+x@gmail.com"}
	for _, in := range bad {
		t.Run("[DSC-04][CHK-03] reject "+in, func(t *testing.T) {
			if got, err := NormalizeEmail(in); err == nil {
				t.Fatalf("NormalizeEmail(%q) = %q, want error", in, got)
			}
		})
	}
}

func TestNormalizePhone(t *testing.T) {
	ok := []struct{ in, want string }{
		{"081234567890", "6281234567890"},
		{"0812-3456-7890", "6281234567890"},
		{"0812 3456 7890", "6281234567890"},
		{"+6281234567890", "6281234567890"},
		{"+62 812-3456-7890", "6281234567890"},
		{"6281234567890", "6281234567890"},
		{"  081234567890  ", "6281234567890"},
		{"(0812) 3456 7890", "6281234567890"},
		{"0812345678", "62812345678"},         // shortest allowed
		{"08123456789012", "628123456789012"}, // longest allowed
		{"08123456789", "628123456789"},
		{"0895123456789", "62895123456789"},
		{"+62-857-1234-5678", "6285712345678"},
	}
	for _, c := range ok {
		t.Run("[DSC-04][CHK-03] "+c.in, func(t *testing.T) {
			got, err := NormalizePhone(c.in)
			if err != nil || got != c.want {
				t.Fatalf("NormalizePhone(%q) = %q, %v; want %q", c.in, got, err, c.want)
			}
		})
	}
	bad := []string{
		"", "   ", "abc", "0812abc4567", "021123456789", "0712345678901", "08012345678",
		"0812345", "081234567", "08123456789012345", "081234567890123456",
		"+6208123456789", "620812345678", "+1 415 555 2671", "62-", "+", "0812+3456789",
		"++6281234567890", "00628123456789", "8123456789",
	}
	for _, in := range bad {
		t.Run("[DSC-04][CHK-03] reject "+in, func(t *testing.T) {
			if got, err := NormalizePhone(in); err == nil {
				t.Fatalf("NormalizePhone(%q) = %q, want error", in, got)
			}
		})
	}
}
