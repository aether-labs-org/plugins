# AWS4 shapes - XML patterns

Copy these patterns; change ids, labels, geometry and attributes. Every shape name used must be
in `providers/aws/aws4-allowlist.txt` and, to avoid an old-name warning, in
`providers/aws/aws4-library.tsv` (both generated from the draw.io AWS4 palettes; column 2 of the
library is the category colour of a name). Text fonts, connectors, layers, legend, footer,
tooltips and tags are in `../style.md`; every style below already carries the text fragment
`fontFamily=Helvetica;fontSize=12;fontColor=#232F3E`.

## Containers (groups)

The official group styles, with the label colour set to `#232F3E` (`../style.md`). Containers live on
layer `1`, nested by `parent`. AWS Cloud holds the Region; the Region holds the VPC.

```xml
<object id="cloud" label="AWS Cloud" sa_kind="account">
  <mxCell style="outlineConnect=0;gradientColor=none;html=1;whiteSpace=wrap;fontStyle=0;container=1;pointerEvents=0;collapsible=0;recursiveResize=0;shape=mxgraph.aws4.group;grIcon=mxgraph.aws4.group_aws_cloud_alt;strokeColor=#232F3E;fillColor=none;verticalAlign=top;align=left;spacingLeft=30;dashed=0;fontFamily=Helvetica;fontSize=12;fontColor=#232F3E;" vertex="1" parent="1">
    <mxGeometry x="160" y="40" width="860" height="460" as="geometry"/>
  </mxCell>
</object>
<object id="region" label="sa-east-1" sa_kind="region" link="data:page/id,dr">
  <mxCell style="outlineConnect=0;gradientColor=none;html=1;whiteSpace=wrap;fontStyle=0;container=1;pointerEvents=0;collapsible=0;recursiveResize=0;shape=mxgraph.aws4.group;grIcon=mxgraph.aws4.group_region;strokeColor=#00A4A6;fillColor=none;verticalAlign=top;align=left;spacingLeft=30;dashed=1;fontFamily=Helvetica;fontSize=12;fontColor=#232F3E;" vertex="1" parent="cloud">
    <mxGeometry x="120" y="40" width="720" height="390" as="geometry"/>
  </mxCell>
</object>
<object id="vpc" label="VPC app 10.0.0.0/16" sa_kind="vpc" cidr="10.0.0.0/16" link="data:page/id,network">
  <mxCell style="outlineConnect=0;gradientColor=none;html=1;whiteSpace=wrap;fontStyle=0;container=1;pointerEvents=0;collapsible=0;recursiveResize=0;shape=mxgraph.aws4.group;grIcon=mxgraph.aws4.group_vpc2;strokeColor=#8C4FFF;fillColor=none;verticalAlign=top;align=left;spacingLeft=30;dashed=0;fontFamily=Helvetica;fontSize=12;fontColor=#232F3E;" vertex="1" parent="region">
    <mxGeometry x="20" y="40" width="680" height="330" as="geometry"/>
  </mxCell>
</object>
<object id="az-a" label="sa-east-1a" sa_kind="az">
  <mxCell style="fillColor=none;strokeColor=#147EBA;dashed=1;verticalAlign=top;fontStyle=0;whiteSpace=wrap;html=1;container=1;collapsible=0;fontFamily=Helvetica;fontSize=12;fontColor=#232F3E;" vertex="1" parent="vpc">
    <mxGeometry x="100" y="40" width="540" height="175" as="geometry"/>
  </mxCell>
</object>
<object id="pub-a" label="Public subnet 10.0.1.0/24" sa_kind="subnet-public" cidr="10.0.1.0/24">
  <mxCell style="outlineConnect=0;gradientColor=none;html=1;whiteSpace=wrap;fontStyle=0;container=1;pointerEvents=0;collapsible=0;recursiveResize=0;shape=mxgraph.aws4.group;grIcon=mxgraph.aws4.group_security_group;grStroke=0;strokeColor=#7AA116;fillColor=#F2F6E8;verticalAlign=top;align=left;spacingLeft=30;dashed=0;fontFamily=Helvetica;fontSize=12;fontColor=#232F3E;" vertex="1" parent="az-a">
    <mxGeometry x="20" y="40" width="240" height="120" as="geometry"/>
  </mxCell>
</object>
<object id="priv-a" label="Private subnet 10.0.11.0/24" sa_kind="subnet-private" cidr="10.0.11.0/24">
  <mxCell style="outlineConnect=0;gradientColor=none;html=1;whiteSpace=wrap;fontStyle=0;container=1;pointerEvents=0;collapsible=0;recursiveResize=0;shape=mxgraph.aws4.group;grIcon=mxgraph.aws4.group_security_group;grStroke=0;strokeColor=#00A4A6;fillColor=#E6F6F7;verticalAlign=top;align=left;spacingLeft=30;dashed=0;fontFamily=Helvetica;fontSize=12;fontColor=#232F3E;" vertex="1" parent="az-a">
    <mxGeometry x="280" y="40" width="240" height="120" as="geometry"/>
  </mxCell>
</object>
```

Accounts use `grIcon=mxgraph.aws4.group_aws_cloud_alt` and `sa_kind="account"`. A multi-account
hierarchy (AWS Cloud > account > Region, `group_account`) is not drawn: write "to be confirmed".

A trust boundary is an overlay on the `layer-security` layer, not a container: a dashed red
rectangle with absolute coordinates over what it protects.

```xml
<object id="tb-vpc" label="Trust boundary: private network" sa_kind="trust-boundary">
  <mxCell style="fillColor=none;strokeColor=#DD344C;dashed=1;dashPattern=8 4;container=0;verticalAlign=top;align=right;html=1;whiteSpace=wrap;fontFamily=Helvetica;fontSize=12;fontColor=#232F3E;" vertex="1" parent="layer-security">
    <mxGeometry x="300" y="120" width="680" height="330" as="geometry"/>
  </mxCell>
</object>
```

## Service icons

Two kinds (`../style.md`): a service icon is `shape=mxgraph.aws4.resourceIcon;resIcon=<name>` with
`strokeColor=#ffffff`; a resource icon is `shape=mxgraph.aws4.<name>` with `strokeColor=none`. The
fill is always the category colour of the name.

| Service | Style fragment | Category |
|---|---|---|
| Application Load Balancer | `shape=mxgraph.aws4.application_load_balancer` (resource) | Networking `#8C4FFF` |
| NAT Gateway | `shape=mxgraph.aws4.nat_gateway` (resource) | Networking `#8C4FFF` |
| Internet Gateway | `shape=mxgraph.aws4.internet_gateway` (resource) | Networking `#8C4FFF` |
| CloudFront | `shape=mxgraph.aws4.resourceIcon;resIcon=mxgraph.aws4.cloudfront` | Networking `#8C4FFF` |
| Route 53 | `shape=mxgraph.aws4.resourceIcon;resIcon=mxgraph.aws4.route_53` | Networking `#8C4FFF` |
| Global Accelerator | `shape=mxgraph.aws4.resourceIcon;resIcon=mxgraph.aws4.global_accelerator` | Networking `#8C4FFF` |
| API Gateway | `shape=mxgraph.aws4.resourceIcon;resIcon=mxgraph.aws4.api_gateway` | Application Integration `#E7157B` |
| SQS | `shape=mxgraph.aws4.resourceIcon;resIcon=mxgraph.aws4.sqs` | Application Integration `#E7157B` |
| SNS | `shape=mxgraph.aws4.resourceIcon;resIcon=mxgraph.aws4.sns` | Application Integration `#E7157B` |
| EventBridge | `shape=mxgraph.aws4.resourceIcon;resIcon=mxgraph.aws4.eventbridge` | Application Integration `#E7157B` |
| Step Functions | `shape=mxgraph.aws4.resourceIcon;resIcon=mxgraph.aws4.step_functions` | Application Integration `#E7157B` |
| Lambda | `shape=mxgraph.aws4.resourceIcon;resIcon=mxgraph.aws4.lambda` | Compute `#ED7100` |
| EC2 | `shape=mxgraph.aws4.resourceIcon;resIcon=mxgraph.aws4.ec2` | Compute `#ED7100` |
| ECS / Fargate | `shape=mxgraph.aws4.resourceIcon;resIcon=mxgraph.aws4.fargate` | Compute `#ED7100` |
| EKS | `shape=mxgraph.aws4.resourceIcon;resIcon=mxgraph.aws4.eks` | Containers `#ED7100` |
| RDS | `shape=mxgraph.aws4.resourceIcon;resIcon=mxgraph.aws4.rds` | Database `#C925D1` |
| Aurora | `shape=mxgraph.aws4.resourceIcon;resIcon=mxgraph.aws4.aurora` | Database `#C925D1` |
| DynamoDB | `shape=mxgraph.aws4.resourceIcon;resIcon=mxgraph.aws4.dynamodb` | Database `#C925D1` |
| ElastiCache | `shape=mxgraph.aws4.resourceIcon;resIcon=mxgraph.aws4.elasticache` | Database `#C925D1` |
| S3 | `shape=mxgraph.aws4.resourceIcon;resIcon=mxgraph.aws4.s3` | Storage `#7AA116` |
| CloudWatch | `shape=mxgraph.aws4.resourceIcon;resIcon=mxgraph.aws4.cloudwatch_2` | Management and Governance `#E7157B` |
| Organizations | `shape=mxgraph.aws4.resourceIcon;resIcon=mxgraph.aws4.organizations` | Management and Governance `#E7157B` |
| KMS | `shape=mxgraph.aws4.resourceIcon;resIcon=mxgraph.aws4.key_management_service` | Security `#DD344C` |
| Secrets Manager | `shape=mxgraph.aws4.resourceIcon;resIcon=mxgraph.aws4.secrets_manager` | Security `#DD344C` |
| WAF | `shape=mxgraph.aws4.resourceIcon;resIcon=mxgraph.aws4.waf` | Security `#DD344C` |
| Shield | `shape=mxgraph.aws4.resourceIcon;resIcon=mxgraph.aws4.shield` | Security `#DD344C` |
| IAM | `shape=mxgraph.aws4.resourceIcon;resIcon=mxgraph.aws4.identity_and_access_management` | Security `#DD344C` |
| Bedrock | `shape=mxgraph.aws4.resourceIcon;resIcon=mxgraph.aws4.bedrock` | AI/ML `#01A88D` |
| Users | `shape=mxgraph.aws4.users` (resource) | General `#232F3D` |

A name that is not in this table is looked up in `providers/aws/aws4-library.tsv`; if it is not
there either, pick another service or draw a labelled rectangle - never guess a name.

A service icon (Aurora, the database of the order flow; it holds personal data, so it carries the tag
`personal-data`) with its tooltip attributes (`../style.md`):

```xml
<object id="db" label="Aurora - pedidos, dados pessoais" component_id="orders-db" tags="personal-data" owner="Time Dados" sla="a confirmar" runbook="a confirmar" placeholders="1" tooltip="Dono: %owner%&lt;br&gt;SLA: %sla%&lt;br&gt;Runbook: %runbook%">
  <mxCell style="outlineConnect=0;dashed=0;verticalLabelPosition=bottom;verticalAlign=top;align=center;html=1;fontStyle=0;aspect=fixed;fillColor=#C925D1;strokeColor=#ffffff;shape=mxgraph.aws4.resourceIcon;resIcon=mxgraph.aws4.aurora;fontFamily=Helvetica;fontSize=12;fontColor=#232F3E;" vertex="1" parent="priv-a">
    <mxGeometry x="150" y="40" width="60" height="60" as="geometry"/>
  </mxCell>
</object>
```

A resource icon (the ALB):

```xml
<object id="alb" label="ALB" component_id="web-alb" owner="Time Plataforma" sla="99,9% mensal" runbook="https://runbooks.example.com/alb" placeholders="1" tooltip="Dono: %owner%&lt;br&gt;SLA: %sla%&lt;br&gt;Runbook: %runbook%">
  <mxCell style="outlineConnect=0;dashed=0;verticalLabelPosition=bottom;verticalAlign=top;align=center;html=1;fontStyle=0;aspect=fixed;gradientColor=none;fillColor=#8C4FFF;strokeColor=none;pointerEvents=1;shape=mxgraph.aws4.application_load_balancer;fontFamily=Helvetica;fontSize=12;fontColor=#232F3E;" vertex="1" parent="pub-a">
    <mxGeometry x="150" y="40" width="60" height="60" as="geometry"/>
  </mxCell>
</object>
```

Global services (CloudFront, Route 53, IAM...) use the same icon pattern with the tag `global`, with
`parent` the AWS Cloud container (`cloud`), not the Region.

## Flows

Connectors are on the `layer-flow` layer and follow `../style.md` (orthogonal, `jumpStyle=gap`,
numbered labels, `main-path` animated, `data-access` dashed); copy the XML there.
