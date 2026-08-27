package lock

import "testing"

type strategyCase struct {
	name      string
	successes int
	failures  int
	total     int
	want      bool
}

var consensusMetCases = []strategyCase{
	{"3_success_0_failure_of_3", 3, 0, 3, true}, {"2_success_1_failure_of_3", 2, 1, 3, true},
	{"2_success_0_failure_of_3", 2, 0, 3, true}, {"1_success_2_failure_of_3", 1, 2, 3, false},
	{"1_success_1_failure_of_3", 1, 1, 3, false}, {"1_success_0_failure_of_3", 1, 0, 3, false},
	{"0_success_3_failure_of_3", 0, 3, 3, false}, {"0_success_2_failure_of_3", 0, 2, 3, false},
	{"0_success_1_failure_of_3", 0, 1, 3, false}, {"0_success_0_failure_of_3", 0, 0, 3, false},
	{"2_success_0_failure_of_2", 2, 0, 2, true}, {"1_success_1_failure_of_2", 1, 1, 2, false},
	{"1_success_0_failure_of_2", 1, 0, 2, false}, {"0_success_2_failure_of_2", 0, 2, 2, false},
	{"0_success_1_failure_of_2", 0, 1, 2, false}, {"0_success_0_failure_of_2", 0, 0, 2, false},
}

var consensusCanBeMetCases = []strategyCase{
	{"3_success_0_failure_of_3", 3, 0, 3, true}, {"2_success_1_failure_of_3", 2, 1, 3, true},
	{"2_success_0_failure_of_3", 2, 0, 3, true}, {"1_success_2_failure_of_3", 1, 2, 3, false},
	{"1_success_1_failure_of_3", 1, 1, 3, true}, {"1_success_0_failure_of_3", 1, 0, 3, true},
	{"0_success_3_failure_of_3", 0, 3, 3, false}, {"0_success_2_failure_of_3", 0, 2, 3, false},
	{"0_success_1_failure_of_3", 0, 1, 3, true}, {"0_success_0_failure_of_3", 0, 0, 3, true},
	{"2_success_0_failure_of_2", 2, 0, 2, true}, {"1_success_1_failure_of_2", 1, 1, 2, false},
	{"1_success_0_failure_of_2", 1, 0, 2, true}, {"0_success_2_failure_of_2", 0, 2, 2, false},
	{"0_success_1_failure_of_2", 0, 1, 2, false}, {"0_success_0_failure_of_2", 0, 0, 2, true},
}

var unanimousMetCases = []strategyCase{
	{"3_success_0_failure_of_3", 3, 0, 3, true}, {"2_success_1_failure_of_3", 2, 1, 3, false},
	{"2_success_0_failure_of_3", 2, 0, 3, false}, {"1_success_2_failure_of_3", 1, 2, 3, false},
	{"1_success_1_failure_of_3", 1, 1, 3, false}, {"1_success_0_failure_of_3", 1, 0, 3, false},
	{"0_success_3_failure_of_3", 0, 3, 3, false}, {"0_success_2_failure_of_3", 0, 2, 3, false},
	{"0_success_1_failure_of_3", 0, 1, 3, false}, {"0_success_0_failure_of_3", 0, 0, 3, false},
	{"2_success_0_failure_of_2", 2, 0, 2, true}, {"1_success_1_failure_of_2", 1, 1, 2, false},
	{"1_success_0_failure_of_2", 1, 0, 2, false}, {"0_success_2_failure_of_2", 0, 2, 2, false},
	{"0_success_1_failure_of_2", 0, 1, 2, false}, {"0_success_0_failure_of_2", 0, 0, 2, false},
}

var unanimousCanBeMetCases = []strategyCase{
	{"3_success_0_failure_of_3", 3, 0, 3, true}, {"2_success_1_failure_of_3", 2, 1, 3, false},
	{"2_success_0_failure_of_3", 2, 0, 3, true}, {"1_success_2_failure_of_3", 1, 2, 3, false},
	{"1_success_1_failure_of_3", 1, 1, 3, false}, {"1_success_0_failure_of_3", 1, 0, 3, true},
	{"0_success_3_failure_of_3", 0, 3, 3, false}, {"0_success_2_failure_of_3", 0, 2, 3, false},
	{"0_success_1_failure_of_3", 0, 1, 3, false}, {"0_success_0_failure_of_3", 0, 0, 3, true},
	{"2_success_0_failure_of_2", 2, 0, 2, true}, {"1_success_1_failure_of_2", 1, 1, 2, false},
	{"1_success_0_failure_of_2", 1, 0, 2, true}, {"0_success_2_failure_of_2", 0, 2, 2, false},
	{"0_success_1_failure_of_2", 0, 1, 2, false}, {"0_success_0_failure_of_2", 0, 0, 2, true},
}

func TestConsensusStrategyMet(t *testing.T) {
	strategy := ConsensusStrategy{}
	for _, tc := range consensusMetCases {
		t.Run(tc.name, func(t *testing.T) {
			if got := strategy.IsMet(tc.successes, tc.total); got != tc.want {
				t.Fatalf("IsMet(%d, %d) = %v, want %v", tc.successes, tc.total, got, tc.want)
			}
		})
	}
}

func TestConsensusStrategyCanBeMet(t *testing.T) {
	strategy := ConsensusStrategy{}
	for _, tc := range consensusCanBeMetCases {
		t.Run(tc.name, func(t *testing.T) {
			if got := strategy.CanBeMet(tc.failures, tc.total); got != tc.want {
				t.Fatalf("CanBeMet(%d, %d) = %v, want %v", tc.failures, tc.total, got, tc.want)
			}
		})
	}
}

func TestUnanimousStrategyMet(t *testing.T) {
	strategy := UnanimousStrategy{}
	for _, tc := range unanimousMetCases {
		t.Run(tc.name, func(t *testing.T) {
			if got := strategy.IsMet(tc.successes, tc.total); got != tc.want {
				t.Fatalf("IsMet(%d, %d) = %v, want %v", tc.successes, tc.total, got, tc.want)
			}
		})
	}
}

func TestUnanimousStrategyCanBeMet(t *testing.T) {
	strategy := UnanimousStrategy{}
	for _, tc := range unanimousCanBeMetCases {
		t.Run(tc.name, func(t *testing.T) {
			if got := strategy.CanBeMet(tc.failures, tc.total); got != tc.want {
				t.Fatalf("CanBeMet(%d, %d) = %v, want %v", tc.failures, tc.total, got, tc.want)
			}
		})
	}
}

func TestStrategyContractMethodsOneToOne(t *testing.T) {
	t.Run("ConsensusStrategyTest/testMet", TestConsensusStrategyMet)
	t.Run("ConsensusStrategyTest/testCanBeMet", TestConsensusStrategyCanBeMet)
	t.Run("UnanimousStrategyTest/testMet", TestUnanimousStrategyMet)
	t.Run("UnanimousStrategyTest/testCanBeMet", TestUnanimousStrategyCanBeMet)
}
