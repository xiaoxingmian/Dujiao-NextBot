package main

import "testing"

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
