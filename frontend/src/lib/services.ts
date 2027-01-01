import { Kind } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/catalog";

/** What every stage offers, in alphabetical order. The sidebar begins with those closed that often have very many resources. */
export const services = [
  { service: "apigateway", view: "apis", label: "API Gateway", kind: Kind.API, closed: true },
  { service: "logs", view: "logGroups", label: "CloudWatch Logs", kind: undefined, closed: false },
  { service: "dashboards", view: "dashboards", label: "Dashboards", kind: Kind.Dashboard, closed: false },
  { service: "dynamodb", view: "tables", label: "DynamoDB", kind: Kind.Table, closed: true },
  { service: "ec2", view: "instances", label: "EC2", kind: Kind.Instance, closed: true },
  { service: "ecr", view: "repositories", label: "ECR", kind: Kind.Repository, closed: true },
  { service: "ecs", view: "clusters", label: "ECS", kind: Kind.Cluster, closed: false },
  { service: "elasticache", view: "caches", label: "ElastiCache", kind: Kind.Cache, closed: true },
  { service: "lambda", view: "functions", label: "Lambda", kind: Kind.Function, closed: true },
  { service: "parameters", view: "parameters", label: "Parameter Store", kind: Kind.Parameter, closed: true },
  { service: "rds", view: "databases", label: "RDS", kind: Kind.Database, closed: true },
  { service: "secrets", view: "secrets", label: "Secrets Manager", kind: Kind.Secret, closed: true },
  { service: "sns", view: "topics", label: "SNS", kind: Kind.Topic, closed: true },
  { service: "sqs", view: "queues", label: "SQS", kind: Kind.Queue, closed: true },
  { service: "stepfunctions", view: "stateMachines", label: "Step Functions", kind: Kind.StateMachine, closed: false },
] as const;
