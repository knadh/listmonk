{% set result = op.responses["202"] | default(value=op.responses["200"]) %}
{% if result["$ref"] %}
  {% set key = result["$ref"] | split(pat="/") | last %}
  {% set result = api.components.responses[key] %}
{% endif %}
{% for mime, content in result.content %}
  {% if loop.first %}
    {% set_global response = content %}
    {% set_global responseType = mime %}
  {% endif %}
{% endfor %}
{% if op["x-codeSamples"] %}
{% for sample in op["x-codeSamples"] %}
{% if sample["x-anchor"] %}<span id="{{ sample["x-anchor"] }}"></span>

{% endif %}
### Example request{% if sample.label %} ({{ sample.label }}){% endif %}

{{ sample["x-intro"] | default(value="") }}

```{{ sample.lang | lower }}
{{ sample.source }}
```
{% if sample["x-response"] %}
  {% set key = sample["x-response"] %}
  {% set example = response.examples[key].value %}
  {% include "api/response.md" %}
{% endif %}
{% endfor %}
{% else %}
{% set endpoint = op.servers | default(value=api.servers) | first %}
{% set url = endpoint.url ~ e.path %}
{% for p in op.parameters | default(value=[]) %}
  {% if p.in == "path" %}
    {% set_global url = url | replace(from="{" ~ p.name ~ "}", to=p.example ~ "") %}
  {% endif %}
{% endfor %}
{% set curl = "curl" %}
{% if op.security != [] %}{% set curl = curl ~ " -u 'api_user:token'" %}{% endif %}
{% if e.method != "GET" and (e.method != "POST" or not op.requestBody) %}
  {% set curl = curl ~ " -X " ~ e.method %}
{% endif %}
### Example request{% if op["x-example-anchor"] %} {{ "{#" ~ op["x-example-anchor"] ~ "}" }}{% endif %}

```shell
{{ curl }} '{{ url }}'{% if op.requestBody %} \
    -H 'Content-Type: application/json' \
    --data '{{ request.example | json_encode(pretty=true) | replace(from="\n", to="\n    ") | replace(from="'", to="'\\''") | safe }}'{% endif %}
```
{% endif %}

{% if response.example is defined %}
  {% set example = response.example %}
  {% include "api/response.md" %}
{% endif %}
