package models

// AssetTrackingTemplate identifies the template type for field definitions.
type AssetTrackingTemplate string

const (
	// AssetTrackingTemplateAsset is the asset template.
	AssetTrackingTemplateAsset AssetTrackingTemplate = "asset"
	// AssetTrackingTemplateRoom is the room template.
	AssetTrackingTemplateRoom AssetTrackingTemplate = "room"
	// AssetTrackingTemplatePerson is the person template.
	AssetTrackingTemplatePerson AssetTrackingTemplate = "person"
)

// FieldTypeName identifies the type of a field definition.
type FieldTypeName string

const (
	// FieldTypeAttachment is an attachment field.
	FieldTypeAttachment FieldTypeName = "ATTACHMENT"
	// FieldTypeBarcode is a barcode field.
	FieldTypeBarcode FieldTypeName = "BARCODE"
	// FieldTypeBoolean is a boolean field.
	FieldTypeBoolean FieldTypeName = "BOOLEAN"
	// FieldTypeCategory is a category field (see Client.CategoriesList).
	FieldTypeCategory FieldTypeName = "CATEGORY"
	// FieldTypeCoordinates is a coordinates field.
	FieldTypeCoordinates FieldTypeName = "COORDINATES"
	// FieldTypeDate is a date field.
	FieldTypeDate FieldTypeName = "DATE"
	// FieldTypeDatetime is a datetime field.
	FieldTypeDatetime FieldTypeName = "DATETIME"
	// FieldTypeDecimal is a decimal field.
	FieldTypeDecimal FieldTypeName = "DECIMAL"
	// FieldTypeDropdown is a dropdown field.
	FieldTypeDropdown FieldTypeName = "DROPDOWN"
	// FieldTypeFieldValueComparison is a field value comparison field.
	FieldTypeFieldValueComparison FieldTypeName = "FIELD_VALUE_COMPARISON"
	// FieldTypeLink is a link field.
	FieldTypeLink FieldTypeName = "LINK"
	// FieldTypeLinkedAssets is a linked assets field.
	FieldTypeLinkedAssets FieldTypeName = "LINKED_ASSETS"
	// FieldTypeLinkedLocation is a linked location field.
	FieldTypeLinkedLocation FieldTypeName = "LINKED_LOCATION"
	// FieldTypeLinkedPerson is a linked person field.
	FieldTypeLinkedPerson FieldTypeName = "LINKED_PERSON"
	// FieldTypeLinkedRoom is a linked room field.
	FieldTypeLinkedRoom FieldTypeName = "LINKED_ROOM"
	// FieldTypeLinkedUser is a linked user field.
	FieldTypeLinkedUser FieldTypeName = "LINKED_USER"
	// FieldTypeLongText is a long text field.
	FieldTypeLongText FieldTypeName = "LONG_TEXT"
	// FieldTypeMoney is a money field.
	FieldTypeMoney FieldTypeName = "MONEY"
	// FieldTypeMultiSelect is a multi-select dropdown field. Its default value
	// is a list of strings.
	FieldTypeMultiSelect FieldTypeName = "MULTI_SELECT"
	// FieldTypeNumber is a number field.
	FieldTypeNumber FieldTypeName = "NUMBER"
	// FieldTypeReminder is a reminder field.
	FieldTypeReminder FieldTypeName = "REMINDER"
	// FieldTypeText is a text field.
	FieldTypeText FieldTypeName = "TEXT"
)

// Well-known field attribute types carried in FieldDefinition.Attributes.
const (
	// FieldAttributeMandatory marks a field as required when creating a
	// resource. Its value is "yes" when the field is mandatory.
	FieldAttributeMandatory = "mandatory"
)

// mandatoryAttributeValue is the FieldAttribute value that marks a field
// as required.
const mandatoryAttributeValue = "yes"

// ConstraintAllowedValues is the FieldValueConstraint type that enumerates
// the permitted values for a constrained field (e.g. a DROPDOWN).
const ConstraintAllowedValues = "allowed_values"

// SystemManagedFieldKeys are field keys the server manages itself. These may
// be reported as mandatory by the field-definitions endpoint but must not be
// sent when creating a resource — the server fills them in.
var SystemManagedFieldKeys = map[string]bool{
	"id":                                 true,
	"uuid":                               true,
	"person_uuid":                        true,
	"user_uuid":                          true,
	"asset_uuid":                         true,
	"room_uuid":                          true,
	"location_uuid":                      true,
	"created_at":                         true,
	"updated_at":                         true,
	"updated_by_user_id":                 true,
	"imported_by_user_id":                true,
	"imported_with_template_id":          true,
	"imported_at":                        true,
	"created_on_import_with_template_id": true,
}

// FieldValueConstraint defines a constraint on a field's value.
// Value can be a string, int, or []string depending on the constraint type.
type FieldValueConstraint struct {
	Type  string `json:"type"`
	Value any    `json:"value"`
}

// FieldAttribute defines an attribute on a field definition.
// Value is a string or number depending on the attribute type.
type FieldAttribute struct {
	Type  string `json:"type"`
	Value any    `json:"value"`
}

// FieldRelation defines a relation between field definitions.
type FieldRelation struct {
	Type             string `json:"type"`
	FieldUUID        string `json:"field_uuid"`
	ComparisonValues []any  `json:"comparison_values,omitempty"`
}

// FieldDefinitionFieldType describes the type and constraints of a field definition.
type FieldDefinitionFieldType struct {
	Name        FieldTypeName          `json:"name"`
	Constraints []FieldValueConstraint `json:"constraints"`
}

// FieldDefinition represents a field definition in the seventhings API.
type FieldDefinition struct {
	UUID       string                   `json:"uuid"`
	FieldKey   string                   `json:"field_key"`
	FieldType  FieldDefinitionFieldType `json:"field_type"`
	Label      string                   `json:"label"`
	Attributes []FieldAttribute         `json:"attributes"`
	Relations  []FieldRelation          `json:"relations,omitempty"`
	Comment    *string                  `json:"comment"`
	// DefaultValue is a bool, number or string, or a list of strings for
	// MULTI_SELECT fields (decoded as []any; see DefaultValueStrings).
	DefaultValue   any   `json:"default_value"`
	PossibleValues []any `json:"possible_values"`
	// IsMetaField marks fields managed by the system rather than defined by the
	// customer. Read-only; not sent on create or update.
	IsMetaField bool `json:"is_meta_field"`
}

// DefaultValueStrings returns the default value as a string slice when it is a
// list of strings (MULTI_SELECT) and whether it was one. A []string default
// (as set on a request) is returned as is.
func (d FieldDefinition) DefaultValueStrings() ([]string, bool) {
	switch v := d.DefaultValue.(type) {
	case []string:
		return v, true
	case []any:
		out := make([]string, 0, len(v))
		for _, e := range v {
			s, ok := e.(string)
			if !ok {
				return nil, false
			}
			out = append(out, s)
		}
		return out, true
	}
	return nil, false
}

// Attribute returns the value of the named attribute and whether it was present.
func (d FieldDefinition) Attribute(attrType string) (any, bool) {
	for _, a := range d.Attributes {
		if a.Type == attrType {
			return a.Value, true
		}
	}
	return nil, false
}

// IsMandatory reports whether the field is configured as required for this
// instance. Mandatory fields must be supplied when creating a resource
// (object/asset, room, person) for the field definition's template, unless the
// key is system-managed (see SystemManagedFieldKeys).
func (d FieldDefinition) IsMandatory() bool {
	v, ok := d.Attribute(FieldAttributeMandatory)
	return ok && v == mandatoryAttributeValue
}

// AllowedValues returns the permitted values for a constrained field (e.g. a
// DROPDOWN) and whether such a constraint is present.
func (t FieldDefinitionFieldType) AllowedValues() ([]any, bool) {
	for _, c := range t.Constraints {
		if c.Type == ConstraintAllowedValues {
			if vals, ok := c.Value.([]any); ok {
				return vals, true
			}
		}
	}
	return nil, false
}

// CreateFieldDefinition is the request body for creating a field definition.
type CreateFieldDefinition struct {
	FieldType      FieldDefinitionFieldType `json:"field_type"`
	Label          string                   `json:"label"`
	Attributes     []FieldAttribute         `json:"attributes"`
	Relations      []FieldRelation          `json:"relations"`
	Comment        *string                  `json:"comment"`
	DefaultValue   any                      `json:"default_value"`
	PossibleValues []any                    `json:"possible_values"`
}

// UpdateFieldDefinition is the request body for updating a field definition.
// The PUT endpoint requires UUID and FieldKey in addition to the creation fields.
type UpdateFieldDefinition struct {
	UUID           string                   `json:"uuid"`
	FieldKey       string                   `json:"field_key"`
	FieldType      FieldDefinitionFieldType `json:"field_type"`
	Label          string                   `json:"label"`
	Attributes     []FieldAttribute         `json:"attributes"`
	Relations      []FieldRelation          `json:"relations"`
	Comment        *string                  `json:"comment"`
	DefaultValue   any                      `json:"default_value"`
	PossibleValues []any                    `json:"possible_values"`
}
