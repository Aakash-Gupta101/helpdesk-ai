package service

import "golang.org/x/crypto/bcrypt"

// HashPassword stores a slow, salted hash instead of the password itself.
// bcrypt only reads the first 72 bytes, so the handler caps passwords at 72.
func HashPassword(plain string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(plain), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(hash), nil
}

func checkPassword(hash, plain string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(plain)) == nil
}
