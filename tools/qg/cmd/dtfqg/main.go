// Command dtfqg runs the DigiTFactory Go quality-gate analyzers.
package main

import (
	qg "github.com/Ekstrem/DigiTFactory.Go.Libraries/tools/qg"
	"golang.org/x/tools/go/analysis/multichecker"
)

func main() {
	multichecker.Main(
		qg.Analyzer,
		qg.SpecPureAnalyzer,
		qg.OperationResultAnalyzer,
		qg.PublishableAnalyzer,
		qg.DomainDepsAnalyzer,
		qg.QueryReadAnalyzer,
		qg.HandlerScopeAnalyzer,
		qg.NoImplementedAnalyzer,
		qg.CustomInfraAnalyzer,
		qg.APIAnalyzer,
		qg.ContextIdentityAnalyzer,
		qg.SerializationAnalyzer,
		qg.EventVersionAnalyzer,
		qg.AnemicModelAnalyzer,
		qg.AggregateContractAnalyzer,
		qg.AnemicFactoryAnalyzer,
		qg.SpecInterfaceAnalyzer,
		qg.InternalImplAnalyzer,
		qg.NoAbstractAggregateAnalyzer,
		qg.RequestDTOAnalyzer,
		qg.ControllersAnalyzer,
		qg.HTTPClientAnalyzer,
		qg.MaterializationAnalyzer,
		qg.StorageContractAnalyzer,
		qg.ProjectionContractAnalyzer,
		qg.HandlerLogicAnalyzer,
		qg.CommandCorrelationAnalyzer,
		qg.ActorFromAuthAnalyzer,
		qg.ProviderContractAnalyzer,
		qg.RetryPolicyAnalyzer,
		qg.ContractsDepsAnalyzer,
		qg.HealthRouteAnalyzer,
		qg.ProviderScopeAnalyzer,
		qg.DependencyRegistrationAnalyzer,
	)
}
