package lock

type ConsensusStrategy struct{}

func (ConsensusStrategy) IsMet(successes, total int) bool {
	return successes > total/2
}

func (ConsensusStrategy) CanBeMet(failures, total int) bool {
	return failures < (total+1)/2
}

type UnanimousStrategy struct{}

func (UnanimousStrategy) IsMet(successes, total int) bool {
	return successes == total
}

func (UnanimousStrategy) CanBeMet(failures, _ int) bool {
	return failures == 0
}
