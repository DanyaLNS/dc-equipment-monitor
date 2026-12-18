package config

import (
	"os"
	"strings"
)

// loadDotEnv carga variables desde .env (sin sobrescribir las que ya vienen
// del entorno). Busca en el directorio actual y algunos candidatos comunes,
// para que funcione tanto desde backend/ como desde la raíz del repo.
func loadDotEnv() {
	candidates := []string{
		".env",
		"../.env",
		"../backend/.env",
		"backend/.env",
	}
	for _, c := range candidates {
		if _, err := os.Stat(c); err != nil {
			continue
		}
		data, err := os.ReadFile(c)
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(data), "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			line = strings.TrimPrefix(line, "export ")
			key, value, ok := strings.Cut(line, "=")
			if !ok {
				continue
			}
			key = strings.TrimSpace(key)
			value = strings.TrimSpace(value)
			if key == "" {
				continue
			}
			// Quita comillas envoltorio si existen.
			if len(value) >= 2 {
				if (value[0] == '"' && value[len(value)-1] == '"') || (value[0] == '\'' && value[len(value)-1] == '\'') {
					value = value[1 : len(value)-1]
				}
			}
			if _, exists := os.LookupEnv(key); exists {
				continue
			}
			_ = os.Setenv(key, value)
		}
		// Un solo .env: no seguir buscando en otras rutas.
		break
	}
}
