trigger L2SvSCGRun on L2SvSCG__c (before update, after update) {
    L2Sv.parent('G', Trigger.isBefore, Trigger.old, Trigger.new);
}
