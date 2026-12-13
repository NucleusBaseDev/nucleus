# Diagrams

```mermaid
%% a comment, kept as written
flowchart TD
  A["Start: say \"hi\""] --> B{Choice}   


  B -->|yes| C[Done]
  B -.-> D[(Store)]
```

````mermaid
sequenceDiagram
  Alice->>Bob: send ```code```
  Bob-->>Alice: ok
````
