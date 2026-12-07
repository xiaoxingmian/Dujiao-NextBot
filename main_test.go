package main

import ("testing"; "encoding/json")

func floatPointer(value float64) *float64 { return &value }
func intPointer(value int) *int { return &value }

func TestValidateManualFieldValue(t *testing.T) {
 tests := []struct {
  name string
  field ManualFormField
  value string
  want bool
 }{
  {"required text", ManualFormField{Type:"text", Required:true}, "Alice", true},
  {"missing required", ManualFormField{Type:"text", Required:true}, "", false},
  {"optional empty", ManualFormField{Type:"text"}, "", true},
  {"unicode max length", ManualFormField{Type:"text", MaxLen:intPointer(2)}, "你好", true},
  {"unicode too long", ManualFormField{Type:"textarea", MaxLen:intPointer(2)}, "你好呀", false},
  {"valid email", ManualFormField{Type:"email"}, "user@example.com", true},
  {"invalid email", ManualFormField{Type:"email"}, "not-an-email", false},
  {"valid phone", ManualFormField{Type:"phone"}, "+886-912345678", true},
  {"invalid phone", ManualFormField{Type:"phone"}, "call-me", false},
  {"number in range", ManualFormField{Type:"number", Min:floatPointer(1), Max:floatPointer(10)}, "5.5", true},
  {"number below range", ManualFormField{Type:"number", Min:floatPointer(1)}, "0", false},
  {"regex match", ManualFormField{Type:"text", Regex:"^[A-Z]{3}$"}, "ABC", true},
  {"regex mismatch", ManualFormField{Type:"text", Regex:"^[A-Z]{3}$"}, "Abc", false},
  {"regex flags", ManualFormField{Type:"text", Regex:"/^abc$/i"}, "ABC", true},
  {"select option", ManualFormField{Type:"select", Options:[]any{"A","B"}}, "B", true},
  {"invalid select", ManualFormField{Type:"radio", Options:[]any{"A","B"}}, "C", false},
 }
 for _, tt := range tests {
  t.Run(tt.name, func(t *testing.T) {
   if got := validateManualFieldValue(tt.field, tt.value); got != tt.want {
    t.Fatalf("validateManualFieldValue() = %v, want %v", got, tt.want)
   }
  })
 }
}

func TestPurchaseManualFormDataPreservesCheckboxArray(t *testing.T) {
 bot := &Bot{}
 session := PurchaseSession{ManualFormJSON: `{"features":["A","B"]}`}
 got := bot.purchaseManualFormData(session, 1001)
 values, ok := got["1001"]
 if !ok { t.Fatal("product form values missing") }
 choices, ok := values["features"].([]any)
 if !ok || len(choices) != 2 || choices[0] != "A" || choices[1] != "B" {
  t.Fatalf("checkbox values were not preserved as an array: %#v", values["features"])
 }
}

func TestManualStringSlice(t *testing.T) {
 got := manualStringSlice([]any{"A", "B"})
 if len(got) != 2 || got[0] != "A" || got[1] != "B" {
  t.Fatalf("unexpected slice: %#v", got)
 }
}

func TestManualDeliveryResultReady(t *testing.T) {
	tests := []struct {
		name string
		order MallOrderDetail
		want bool
	}{
		{"processing without result", MallOrderDetail{Fulfillment:&MallFulfillment{Status:"processing"}}, false},
		{"payload attached", MallOrderDetail{Fulfillment:&MallFulfillment{Status:"processing",Payload:"account: demo"}}, true},
		{"delivery data attached", MallOrderDetail{Fulfillment:&MallFulfillment{Status:"completed",DeliveryData:json.RawMessage(`{"account":"demo"}`)}}, true},
		{"completed without payload", MallOrderDetail{Fulfillment:&MallFulfillment{Status:"completed"}}, true},
		{"child order payload", MallOrderDetail{Children:[]MallOrderDetail{{OrderNo:"CHILD-1",Fulfillment:&MallFulfillment{Payload:"license-key"}}}}, true},
		{"waiting without result", MallOrderDetail{Fulfillment:&MallFulfillment{Status:"waiting"}}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := manualDeliveryResultReady(tt.order); got != tt.want {
				t.Fatalf("manualDeliveryResultReady() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestManualFormLocalizedLabels(t *testing.T) {
	field := ManualFormField{Key:"account", Label:map[string]string{"zh-CN":"账号","zh-TW":"帳號","en-US":"Account"}}
	if got := manualFieldLabel(field,"en-US"); got != "Account" { t.Fatalf("English field label = %q",got) }
	if got := manualFieldLabel(field,"zh-TW"); got != "帳號" { t.Fatalf("Traditional Chinese field label = %q",got) }
	if got := manualFormOptionalHint("en-US"); got != "(Optional; send - to skip)" { t.Fatalf("English optional hint = %q",got) }
	option := map[string]any{"value":"email","label":map[string]any{"zh-CN":"邮箱","zh-TW":"電子郵件","en-US":"Email"}}
	if got := manualOptionLabel(option,"en-US"); got != "Email" { t.Fatalf("English option label = %q",got) }
}


func TestHasManualFormFields(t *testing.T) {
	tests := []struct {
		name   string
		schema map[string]any
		want   bool
	}{
		{"no schema", nil, false},
		{"empty schema", map[string]any{}, false},
		{"empty fields", map[string]any{"fields": []any{}}, false},
		{"invalid field entry", map[string]any{"fields": []any{"not-an-object"}}, false},
		{"field without key", map[string]any{"fields": []any{map[string]any{"type": "text"}}}, false},
		{"configured field", map[string]any{"fields": []any{map[string]any{"key": "receiver_name", "type": "text"}}}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := hasManualFormFields(tt.schema); got != tt.want {
				t.Fatalf("hasManualFormFields() = %v, want %v", got, tt.want)
			}
		})
	}
}
