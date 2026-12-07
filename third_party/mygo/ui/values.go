package ui

import "reflect"

// anyString, anyBool and anyFloat read values of named types.
func anyString(v any) string { return reflect.ValueOf(v).String() }
func anyBool(v any) bool     { return reflect.ValueOf(v).Bool() }
func anyFloat(v any) float64 {
	r := reflect.ValueOf(v)
	switch r.Kind() {
	case reflect.Float32, reflect.Float64:
		return r.Float()
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return float64(r.Int())
	}
	return 0
}
