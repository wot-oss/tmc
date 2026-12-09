---
layout: post
permalink: /api
title: REST API
---

When a catalog is exposed with `tmc serve`, it is accessible through a REST API, which is described by an [OpenAPI document][1].
By default, the server listens on port `8080`:

```bash
tmc serve --host 0.0.0.0 --port 8080
```

The API is organized in the following groups:

| Group           | Base Path                             | Purpose                                                        |
|-----------------|---------------------------------------|----------------------------------------------------------------|
| `inventory`     | `/inventory`                          | List, filter and search the metadata of catalog entries        |
| `thing-models`  | `/thing-models`                       | Fetch, import and delete Thing Models                          |
| `attachments`   | `/thing-models/.../.attachments`      | List, fetch, upload and delete attachments                     |
| `authors`       | `/authors`                            | List the authors contained in the inventory                    |
| `manufacturers` | `/manufacturers`                      | List the manufacturers contained in the inventory              |
| `mpns`          | `/mpns`                               | List the manufacturer part numbers contained in the inventory  |
| `repos`         | `/repos`                              | List the repositories served and export the catalog            |
| `health`        | `/healthz`                            | Liveness, readiness and startup probes                         |
| `internal`      | `/info`, `/.completions`              | Static API information and shell completions                   |

If JWT validation is enabled on the server, requests must carry a bearer token in the `Authorization` header.

## Thing Model Catalog - OpenAPI 3.0
{: #openapi-reference}

The reference below is rendered from the [OpenAPI document][1] on the `main` branch.
It is read-only: to try out requests, point an OpenAPI client of your choice to a running `tmc serve` instance.

<link rel="stylesheet" href="https://cdn.jsdelivr.net/npm/swagger-ui-dist@5.17.14/swagger-ui.css" integrity="sha384-wxLW6kwyHktdDGr6Pv1zgm/VGJh99lfUbzSn6HNHBENZlCN7W602k9VkGdxuFvPn" crossorigin="anonymous">
<style>
  #swagger-ui .scheme-container,
  #swagger-ui .information-container { display: none; }
  #swagger-ui .wrapper { padding: 0; max-width: none; }
  #swagger-ui button:focus:not(:focus-visible) { outline: none; }
  .api-chip {
    display: inline-block;
    margin-left: 6px;
    padding: 2px 8px;
    border-radius: 57px;
    background: #7d8492;
    color: #fff;
    font-size: 14px;
    line-height: 1.4;
    vertical-align: middle;
  }
  .api-chip.oas { background: #89bf04; }
  /* undo the docs theme's table styling inside Swagger UI */
  #swagger-ui table { display: table; }
  #swagger-ui table tr { background: transparent; border-top: 0; }
  #swagger-ui table th,
  #swagger-ui table td { border-top: 0; border-left: 0; border-right: 0; }
  #swagger-ui table tbody td { border-bottom: 0; }
</style>

<div id="swagger-ui">
  <noscript>JavaScript is required to render the reference. See the <a href="https://github.com/wot-oss/tmc/blob/main/api/tm-catalog.openapi.yaml">OpenAPI document</a> instead.</noscript>
</div>

<script src="https://cdn.jsdelivr.net/npm/swagger-ui-dist@5.17.14/swagger-ui-bundle.js" integrity="sha384-wmyclcVGX/WhUkdkATwhaK1X1JtiNrr2EoYJ+diV3vj4v6OC5yCeSu+yW13SYJep" crossorigin="anonymous"></script>
<script>
  window.addEventListener("load", function () {
    function addChip(text, className) {
      var chip = document.createElement("span");
      chip.className = className;
      chip.textContent = text;
      document.getElementById("openapi-reference").appendChild(chip);
    }
    var ui = SwaggerUIBundle({
      url: "https://raw.githubusercontent.com/wot-oss/tmc/main/api/tm-catalog.openapi.yaml",
      dom_id: "#swagger-ui",
      deepLinking: false,
      docExpansion: "list",
      defaultModelsExpandDepth: 0,
      supportedSubmitMethods: [],
      onComplete: function () {
        var spec = ui.specSelectors.specJson().toJS();
        addChip(spec.info.version, "api-chip");
        addChip("OAS " + spec.openapi.split(".").slice(0, 2).join("."), "api-chip oas");
      }
    });
  });
</script>

[1]: https://github.com/wot-oss/tmc/blob/main/api/tm-catalog.openapi.yaml
