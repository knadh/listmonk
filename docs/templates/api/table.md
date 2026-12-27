{% set fields = params %}
{% for part in schemas %}
  {% if part["$ref"] %}
    {% set model = part["$ref"] | split(pat="/") | last %}
    {% set part = api.components.schemas[model] %}
  {% endif %}
  {% for name, prop in part.properties | default(value={}) %}
    {% set_global fields = [...fields, {
      "name": name, "schema": prop, "description": prop.description,
      "required": name in requiredFields or name in (part.required | default(value=[])),
      "x-required": prop["x-required"]
    }] %}
  {% endfor %}
{% endfor %}
| Name | Type | Required | Description |
| ---- | ---- | -------- | ----------- |
{% for field in fields -%}
  {% set s = field.schema -%}
  {% set type = s.type -%}
  {% if s.oneOf %}{% set type = s.oneOf[0].type %}{% endif -%}
  {% if type == "array" %}{% set type = s.items.type ~ "[]" %}{% endif -%}
  {% if s.format == "binary" %}{% set type = "file" %}{% endif -%}
  {% if s["x-fields"] %}{% set type = "JSON string" %}{% endif -%}

  {% set required = "No" -%}
  {% if field.required %}{% set required = "Yes" %}{% endif -%}
  {% set description = field.description -%}
  {% if s.enum and ("`" ~ s.enum[0] ~ "`") not in description -%}
    {% set description = description ~ " Options: `" ~ (s.enum | join(sep="`, `")) ~ "`." -%}
  {% endif -%}
  {% if s.default is defined -%}
    {% set description = description ~ " Defaults to `" ~ s.default ~ "`." -%}
  {% endif -%}
| `{{ field.name }}` | {{ type | replace(from="integer", to="number") | replace(from="object", to="JSON") }} | {{ field["x-required"] | default(value=required) }} | {{ description | replace(from="|", to="&#124;") }} |
{% endfor %}
