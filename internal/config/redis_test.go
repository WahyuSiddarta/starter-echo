package config

import "testing"

func TestRedisURL(t *testing.T) {
	t.Setenv("REDIS_URL", "")
	if options, err := loadRedis(readEnvironment()); err != nil || options != nil {
		t.Fatalf("unset REDIS_URL: %v, %v", options, err)
	}

	t.Setenv("REDIS_URL", "redis://user:secret@localhost:6379/2")
	options, err := loadRedis(readEnvironment())
	if err != nil || options.Addr != "localhost:6379" || options.DB != 2 || options.Password != "secret" {
		t.Fatalf("loadRedis = %+v, %v", options, err)
	}

	for _, value := range []string{"localhost:6379", "http://localhost:6379", "redis://localhost:6379/notadb"} {
		t.Setenv("REDIS_URL", value)
		if _, err := loadRedis(readEnvironment()); err == nil {
			t.Fatalf("REDIS_URL=%q was accepted", value)
		}
	}
}
