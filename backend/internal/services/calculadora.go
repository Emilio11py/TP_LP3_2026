package services

// CalcularCreditos convierte las horas de una actividad en créditos CAE con sus topes.
func CalcularCreditos(tipoActividad, organizador string, horas float64) float64 {
	// El tipo de actividad determina qué regla se aplica a las horas informadas.
	switch tipoActividad {
	case "curso_taller":
		// Cada 16 horas de curso o taller equivalen a un crédito, con máximo de 5.
		creditos := horas / 16.0
		if creditos > 5.0 {
			return 5.0 // Cap máximo de 5 CAE
		}
		return creditos

	case "conferencia":
		// Para conferencias, la cantidad de horas por crédito depende del organizador.
		var tasa float64
		switch organizador {
		case "FCYT":
			tasa = 16.0
		case "UC_OTRAS":
			tasa = 32.0
		default: // EXTERNO
			tasa = 48.0
		}
		creditos := horas / tasa
		if creditos > 4.0 {
			return 4.0 // Cap máximo de 4 CAE
		}
		return creditos

	case "investigacion", "extension":
		// Investigación y extensión usan una tasa común y un máximo de 4 créditos.
		creditos := horas / 32.0
		if creditos > 4.0 {
			return 4.0 // Cap máximo de 4 CAE
		}
		return creditos

	default:
		return 0.0
	}
}
