// Archivo main_test.go
// Archivo del Sistema CAE.
package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolverRutaBaseDatosUsaLaBaseBackendDesdeRaiz(t *testing.T) {
	raiz := t.TempDir()
	base := filepath.Join(raiz, "backend", "data", "sistema_cae.db")
	if err := os.MkdirAll(filepath.Dir(base), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(base, []byte("base de prueba"), 0o600); err != nil {
		t.Fatal(err)
	}

	ruta, err := resolverRutaBaseDatos("", raiz)
	if err != nil {
		t.Fatal(err)
	}
	if ruta != base {
		t.Fatalf("ruta = %q, se esperaba %q", ruta, base)
	}
}

func TestResolverRutaBaseDatosNoCreaUnaBaseAusente(t *testing.T) {
	raiz := t.TempDir()
	if _, err := resolverRutaBaseDatos("", raiz); err == nil {
		t.Fatal("se esperaba un error si no existe ninguna base")
	}
	if _, err := os.Stat(filepath.Join(raiz, "data", "sistema_cae.db")); !os.IsNotExist(err) {
		t.Fatalf("la resolución creó un archivo inesperado: %v", err)
	}
}

func TestResolverRutaBaseDatosValidaDBPath(t *testing.T) {
	raiz := t.TempDir()
	base := filepath.Join(raiz, "alternativa.db")
	if err := os.WriteFile(base, []byte("base de prueba"), 0o600); err != nil {
		t.Fatal(err)
	}
	ruta, err := resolverRutaBaseDatos(base, raiz)
	if err != nil {
		t.Fatal(err)
	}
	if ruta != base {
		t.Fatalf("ruta = %q, se esperaba %q", ruta, base)
	}
	if _, err := resolverRutaBaseDatos(filepath.Join(raiz, "ausente.db"), raiz); err == nil {
		t.Fatal("DB_PATH inexistente debe producir un error")
	}
}
