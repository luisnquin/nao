package utils

import "github.com/agnivade/levenshtein"

const maximumLevenshteinDistance = 3

// Using the levenshtein distance algorithm. It returns
// the best candidate between the options to match with
// the target.
//
// Returns an empty result when the nearest distance is greater
// than a third of the target length, capped at 3, so short
// targets only match near-identical candidates.
func CalculateNearestString(candidates []string, target string) string {
	bestCandidate, shorterDistance := "", 100

	for _, opt := range candidates {
		currentDistance := levenshtein.ComputeDistance(target, opt)

		if currentDistance < shorterDistance {
			bestCandidate, shorterDistance = opt, currentDistance
		}
	}

	if shorterDistance > min(maximumLevenshteinDistance, max(1, len(target)/3)) {
		return ""
	}

	return bestCandidate
}
