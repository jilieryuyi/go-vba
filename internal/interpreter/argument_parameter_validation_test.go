package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestValidateProcedureParametersSharedRules(t *testing.T) {
	longType := &ast.TypeReference{Name: "Long"}
	variantType := &ast.TypeReference{Name: "Variant"}
	tests := []struct {
		name            string
		parameters      []*ast.Parameter
		allowParamArray bool
		wantRequired    int
		wantParamArray  int
		wantErr         bool
	}{
		{
			name: "required followed by optional default",
			parameters: []*ast.Parameter{
				{Name: "first", Type: longType},
				{Name: "second", Type: longType, Optional: true, Default: parseExpressionForContext("3")},
			},
			wantRequired: 1, wantParamArray: -1,
		},
		{
			name: "optional variant without default",
			parameters: []*ast.Parameter{
				{Name: "first", Type: variantType, Optional: true},
			},
			wantRequired: 0, wantParamArray: -1,
		},
		{
			name: "required after optional",
			parameters: []*ast.Parameter{
				{Name: "first", Type: longType, Optional: true, Default: parseExpressionForContext("1")},
				{Name: "second", Type: longType},
			},
			wantParamArray: -1, wantErr: true,
		},
		{
			name: "optional typed parameter without default",
			parameters: []*ast.Parameter{
				{Name: "first", Type: longType, Optional: true},
			},
			wantParamArray: -1, wantErr: true,
		},
		{
			name: "Optional parameter followed by final ParamArray",
			parameters: []*ast.Parameter{
				{Name: "offset", Type: longType, Optional: true, Default: parseExpressionForContext("7"), Passing: ast.ByVal},
				{Name: "rest", Type: variantType, ParamArray: true, Passing: ast.ByVal, IsArray: true},
			},
			allowParamArray: true, wantRequired: 0, wantParamArray: 1,
		},
		{
			name: "final ParamArray Variant",
			parameters: []*ast.Parameter{
				{Name: "first", Type: longType},
				{Name: "rest", Type: variantType, ParamArray: true, Passing: ast.ByVal},
			},
			allowParamArray: true, wantRequired: 1, wantParamArray: 1,
		},
		{
			name: "ParamArray rejected for property indices",
			parameters: []*ast.Parameter{
				{Name: "rest", Type: variantType, ParamArray: true, Passing: ast.ByVal},
			},
			allowParamArray: false, wantParamArray: -1, wantErr: true,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			required, paramArray, err := validateProcedureParameters(tc.parameters, tc.allowParamArray)
			if (err != nil) != tc.wantErr {
				t.Fatalf("error = %v, wantErr %v", err, tc.wantErr)
			}
			if err != nil {
				return
			}
			if required != tc.wantRequired || paramArray != tc.wantParamArray {
				t.Fatalf("got required=%d ParamArray=%d; want required=%d ParamArray=%d",
					required, paramArray, tc.wantRequired, tc.wantParamArray)
			}
		})
	}
}


func TestValidateProcedureParametersRejectsInvalidPassingMode(t *testing.T) {
	longType := &ast.TypeReference{Name: "Long"}
	tests := []struct {
		name       string
		parameters []*ast.Parameter
	}{
		{
			name: "required parameter",
			parameters: []*ast.Parameter{{
				Name: "value", Type: longType, Passing: ast.PassingMode(2),
			}},
		},
		{
			name: "optional parameter",
			parameters: []*ast.Parameter{{
				Name: "value", Type: longType, Optional: true,
				Default: parseExpressionForContext("1"), Passing: ast.PassingMode(2),
			}},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := validateProcedureParameters(tc.parameters, true); err == nil {
				t.Fatal("expected invalid passing mode to be rejected")
			}
		})
	}
}

func TestValidateProcedureParametersAcceptsExplicitByRefAndByVal(t *testing.T) {
	longType := &ast.TypeReference{Name: "Long"}
	for _, mode := range []ast.PassingMode{ast.ByRef, ast.ByVal} {
		parameters := []*ast.Parameter{{
			Name: "value", Type: longType, Passing: mode,
		}}
		if _, _, err := validateProcedureParameters(parameters, true); err != nil {
			t.Fatalf("passing mode %d rejected: %v", mode, err)
		}
	}
}


func TestInvokeProcedureDeclarationRejectsInvalidPassingModeBeforeBody(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	procedure := &ast.ProcedureDeclaration{
		Kind: ast.SubProcedure,
		Name: "InvalidPassingMode",
		Parameters: []*ast.Parameter{{
			Name: "value",
			Type: &ast.TypeReference{Name: "Long"},
			Passing: ast.PassingMode(2),
		}},
	}
	_, err := ctx.invokeProcedureDeclaration(procedure, nil, []procedureArgument{{
		value: runtime.Long(1),
	}})
	if err == nil {
		t.Fatal("expected invalid parameter declaration to be rejected")
	}
	if !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("error = %v; want ErrUnsupportedArgument", err)
	}
}


func TestInvokeProcedureDeclarationRejectsNonArrayParamArrayValue(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	procedure := &ast.ProcedureDeclaration{
		Kind: ast.SubProcedure,
		Name: "Collect",
		Parameters: []*ast.Parameter{{
			Name: "values",
			Type: &ast.TypeReference{Name: "Variant", IsVariant: true},
			Passing: ast.ByVal,
			ParamArray: true,
		}},
	}
	_, err := ctx.invokeProcedureDeclaration(procedure, nil, []procedureArgument{{
		value: runtime.Long(7),
	}})
	if err == nil {
		t.Fatal("expected scalar pre-bound value to be rejected for ParamArray")
	}
	if !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("error = %v; want ErrUnsupportedArgument", err)
	}
}


func TestValidateProcedureParametersRejectsDuplicateNamesCaseInsensitively(t *testing.T) {
	longType := &ast.TypeReference{Name: "Long"}
	tests := []struct {
		name string
		parameters []*ast.Parameter
	}{
		{
			name: "required parameters",
			parameters: []*ast.Parameter{
				{Name: "value", Type: longType, Passing: ast.ByVal},
				{Name: "VALUE", Type: longType, Passing: ast.ByRef},
			},
		},
		{
			name: "optional and required parameters",
			parameters: []*ast.Parameter{
				{Name: "fallback", Type: longType, Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("1")},
				{Name: "Fallback", Type: longType, Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("2")},
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := validateProcedureParameters(tc.parameters, true); !errors.Is(err, ErrUnsupportedArgument) {
				t.Fatalf("error = %v, want ErrUnsupportedArgument for duplicate case-insensitive parameter name", err)
			}
		})
	}
}

func TestValidateProcedureParametersRejectsDefaultedParamArray(t *testing.T) {
	parameters := []*ast.Parameter{{
		Name: "values", Type: &ast.TypeReference{Name: "Variant", IsVariant: true},
		Passing: ast.ByVal, ParamArray: true, Default: parseExpressionForContext("Array()"),
	}}
	if _, _, err := validateProcedureParameters(parameters, true); !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("error = %v, want ErrUnsupportedArgument for a defaulted ParamArray", err)
	}
}


func TestValidateProcedureParametersAcceptsByValArrayDeclarations(t *testing.T) {
	longType := &ast.TypeReference{Name: "Long"}
	tests := []struct {
		name      string
		parameter *ast.Parameter
	}{
		{
			name: "array marker",
			parameter: &ast.Parameter{Name: "values", Type: longType, Passing: ast.ByVal, IsArray: true},
		},
		{
			name: "explicit dimensions",
			parameter: &ast.Parameter{Name: "values", Type: longType, Passing: ast.ByVal, Dimensions: []*ast.ArrayBound{{}}},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := validateProcedureParameters([]*ast.Parameter{tc.parameter}, true); err != nil {
				t.Fatalf("validation rejected a valid ByVal array parameter: %v", err)
			}
		})
	}
}

func TestValidateProcedureParametersKeepsByRefArraysAndParamArrayValid(t *testing.T) {
	longType := &ast.TypeReference{Name: "Long"}
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	for _, parameter := range []*ast.Parameter{
		{Name: "values", Type: longType, Passing: ast.ByRef, IsArray: true},
		{Name: "values", Type: variantType, Passing: ast.ByVal, ParamArray: true, IsArray: true},
	} {
		if _, _, err := validateProcedureParameters([]*ast.Parameter{parameter}, true); err != nil {
			t.Fatalf("valid array parameter %s rejected: %v", parameter.Name, err)
		}
	}
}


func TestRegisterModuleAcceptsByValArrayProcedureSignature(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Declarations: []ast.Declaration{
		&ast.ProcedureDeclaration{
			Kind: ast.SubProcedure,
			Name: "IsolatedArrayParameter",
			Parameters: []*ast.Parameter{{
				Name: "values",
				Type: &ast.TypeReference{Name: "Long"},
				Passing: ast.ByVal,
				IsArray: true,
			}},
		},
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("RegisterModule rejected a valid ByVal array signature: %v", err)
	}
	if _, ok := ctx.procedures["isolatedarrayparameter"]; !ok {
		t.Fatal("accepted ByVal array procedure was not published")
	}
}

func TestRegisterModuleRejectedByValArrayFailureDoesNotReserveModuleOrProcedure(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	invalid := &ast.Module{
		Name: "RegistrationRollback",
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "RetryableProcedure",
				Parameters: []*ast.Parameter{
					{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal},
					{Name: "VALUE", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal},
				},
			},
		},
	}
	if err := ctx.RegisterModule(invalid); !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("RegisterModule(invalid) error = %v, want ErrUnsupportedArgument", err)
	}

	// A failed declaration batch must not leave either the module key or its
	// procedure name reserved. Re-registering corrected source under the same
	// identities must succeed.
	corrected := &ast.Module{
		Name: "RegistrationRollback",
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "RetryableProcedure",
			},
		},
	}
	if err := ctx.RegisterModule(corrected); err != nil {
		t.Fatalf("RegisterModule(corrected) after rejected batch = %v", err)
	}
}

func TestValidateProcedureParametersRejectsBlankNames(t *testing.T) {
	for _, name := range []string{"", " ", "\t"} {
		parameters := []*ast.Parameter{{
			Name: name, Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal,
		}}
		if _, _, err := validateProcedureParameters(parameters, true); !errors.Is(err, ErrUnsupportedArgument) {
			t.Fatalf("parameter name %q: error = %v, want ErrUnsupportedArgument", name, err)
		}
	}
}
