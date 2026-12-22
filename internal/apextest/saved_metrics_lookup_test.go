package apextest

import (
	"testing"
)

func TestSavedMetricsRouteBoundary(t *testing.T) {
	const outside = `List<SObject> rows=new List<SObject>{OrgMetric.SObjectType.newSObject(null,true)};
try { insert rows; } catch(DmlException e){System.assertNotEquals('INSUFFICIENT_ACCESS_ON_CROSS_REFERENCE_ENTITY',String.valueOf(e.getDmlStatusCode(0)));}`
	checkLookupBoundary(t, "68.0", plainLookupOrg, "(SeeAllData=true)", outside)
	checkLookupBoundary(t, "68.0", plainLookupOrg, "", "System.runAs(new User(Id=UserInfo.getUserId())){"+outside+"}")
}
