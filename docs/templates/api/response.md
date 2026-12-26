### Example response

{% if responseType == "application/json" %}
```json
{{ example | json_encode(pretty=true) | safe }}
```
{% else %}
```{{ responseType | split(pat="/") | last | replace(from="plain", to="text") }}
{{ example }}
```
{% endif %}
