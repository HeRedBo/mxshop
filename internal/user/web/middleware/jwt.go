package middleware

import (
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

const TokenTTL = 30 * 24 * time.Hour

type Claims struct {
	ID          uint   `json:"id"`
	NickName    string `json:"nick_name"`
	AuthorityId uint   `json:"authority_id"`
	jwt.RegisteredClaims
}

func GenerateToken(key []byte, id uint, nickName string, role uint) (string, time.Time, error) {
	now := time.Now()
	expiresAt := now.Add(TokenTTL)
	claims := Claims{
		ID:          id,
		NickName:    nickName,
		AuthorityId: role,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    "mxshop",
			NotBefore: jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(expiresAt),
		},
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(key)
	if err != nil {
		return "", time.Time{}, err
	}
	return token, expiresAt, nil
}

func ParseToken(key []byte, tokenString string) (*Claims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &Claims{}, func(token *jwt.Token) (any, error) {
		return key, nil
	}, jwt.WithValidMethods([]string{"HS256"}))
	if err != nil {
		return nil, err
	}
	claims, ok := token.Claims.(*Claims)
	if !ok || !token.Valid {
		return nil, errors.New("invalid token")
	}
	return claims, nil
}

func JWTAuth(key []byte) gin.HandlerFunc {
	return func(c *gin.Context) {
		token := c.GetHeader("x-token")
		if token == "" {
			c.JSON(http.StatusUnauthorized, gin.H{"msg": "请登录"})
			c.Abort()
			return
		}

		claims, err := ParseToken(key, token)
		if err != nil {
			if errors.Is(err, jwt.ErrTokenExpired) {
				c.JSON(http.StatusUnauthorized, gin.H{"msg": "授权已过期"})
			} else {
				c.JSON(http.StatusUnauthorized, gin.H{"msg": "未登录"})
			}
			c.Abort()
			return
		}

		c.Set("claims", claims)
		c.Next()
	}
}
