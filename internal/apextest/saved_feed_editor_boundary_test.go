package apextest

import (
	"slices"
	"testing"
)

// The captured rows select the stock CaseFeed post with a default dynamic
// select before any comment exists. These shapes have no native row and keep
// the merge-base outcome.

func checkSavedCommentBoundary(t *testing.T, api, body string, want ...string) {
	t.Helper()
	source := "@isTest private class CommentBoundary {\n@isTest static void probe() {\n" + body + "\n}\n}"
	got, problem := runTier2SavedProbe(t, api, map[string]string{"CommentBoundary": source}, "CommentBoundary", "probe")
	if problem != nil || !slices.Equal(got, want) {
		t.Errorf("got %v, problem %+v, want %v", got, problem, want)
	}
}

const savedCommentOutcome = `
Database.SaveResult result = Database.insert(reply, false);
System.debug(result.isSuccess() ? 'OK' : String.valueOf(result.getErrors()[0].getStatusCode()));
`

// Database.countQuery keeps its own policy at versions with no stock-count
// row. The saved 68.0 count is captured as four and is a known gap, so it
// is not pinned here.
func TestSavedCaseFeedCountQueryKeepsMergeBase(t *testing.T) {
	for _, api := range []string{"52.0", "53.0", "54.0", "56.0", "57.0", "60.0", "61.0", "62.0", "64.0"} {
		t.Run(api, func(t *testing.T) {
			checkSavedCommentBoundary(t, api, `System.debug(Database.countQuery('SELECT COUNT() FROM CaseFeed'));`, "0")
		})
	}
}

// A select after a reply does not report stock counters for the post.
func TestSavedCaseFeedSelectAfterReplyKeepsMergeBase(t *testing.T) {
	for _, api := range []string{"67.0", "68.0"} {
		t.Run(api, func(t *testing.T) {
			checkSavedCommentBoundary(t, api, `
List<SObject> posts = Database.query('SELECT Id FROM CaseFeed ORDER BY Id LIMIT 1');
Id observed = posts[0].Id;
SObject reply = Schema.getGlobalDescribe().get('FeedComment').newSObject(null, false);
reply.put('FeedItemId', observed);
reply.put('CommentBody', 'Text');`+savedCommentOutcome+`
System.debug(Database.query('SELECT CommentCount FROM CaseFeed WHERE Id = :observed').size());`, "OK", "0")
		})
	}
}

const savedStockPostSelect = `
Id stock = Database.query('SELECT Id FROM CaseFeed ORDER BY Id LIMIT 1')[0].Id;
`

// The captured select projects only Id. A select of another stock column
// has no native row for its value or row order and keeps the empty feed.
func TestSavedCaseFeedColumnSelectKeepsMergeBase(t *testing.T) {
	for _, api := range []string{"50.0", "66.0", "67.0", "68.0"} {
		t.Run(api, func(t *testing.T) {
			checkSavedCommentBoundary(t, api, `
System.debug(Database.query('SELECT Type FROM CaseFeed ORDER BY Id LIMIT 1').size());
System.debug(Database.query('SELECT Id, Type FROM CaseFeed ORDER BY Id LIMIT 1').size());`, "0", "0")
		})
	}
}

// Delete of the selected stock post takes the ordinary delete path for an
// identity storage does not hold, as on the merge base.
func TestSavedStockPostDeleteKeepsMergeBase(t *testing.T) {
	for _, api := range []string{"50.0", "66.0", "67.0", "68.0"} {
		t.Run(api, func(t *testing.T) {
			checkSavedCommentBoundary(t, api, savedStockPostSelect+`
Database.DeleteResult result = Database.delete(stock, false);
System.debug(result.isSuccess() ? 'OK' : String.valueOf(result.getErrors()[0].getStatusCode()));`, "ENTITY_IS_DELETED")
		})
	}
}
