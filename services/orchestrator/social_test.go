package main

import (
	"strings"
	"testing"
)

func TestSocialConfigNormalize(t *testing.T) {
	c := SocialConfig{Slots: []string{"18:00", "9:00", "18:00"}, Networks: []string{"YouTube", "myspace"}}
	if err := c.Normalize(); err != nil {
		t.Fatal(err)
	}
	if strings.Join(c.Slots, ",") != "09:00,18:00" || strings.Join(c.Networks, ",") != "youtube" || c.Timezone != "America/Bogota" {
		t.Fatalf("normalize: %+v", c)
	}
	bad := SocialConfig{Slots: []string{"08:00", "12:00", "18:00"}}
	if bad.Normalize() == nil {
		t.Fatal("más de 2 horarios debería fallar")
	}
}

func TestSocialText(t *testing.T) {
	title, caption, tags := socialText(Script{Headline: "Tu casino en 7 días", PrimaryText: "Lanza rápido.", CTA: "Pide tu demo", Hashtags: []string{"iGaming", "#casino"}},
		"https://infinite-abyss.com/plataforma?utm_source=google", "#iGaming #B2B", "youtube")
	if title != "Tu casino en 7 días #Shorts" {
		t.Fatalf("title %q", title)
	}
	if !strings.Contains(caption, "utm_source=youtube") || !strings.Contains(caption, "utm_medium=organic") || !strings.Contains(caption, "Pide tu demo 👉") {
		t.Fatalf("caption %q", caption)
	}
	if strings.Join(tags, ",") != "iGaming,B2B,casino" {
		t.Fatalf("tags %v", tags)
	}
}
