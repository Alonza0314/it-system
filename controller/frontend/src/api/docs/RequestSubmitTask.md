# RequestSubmitTask


## Properties

Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**tests** | [**Array&lt;SubmitTaskTest&gt;**](SubmitTaskTest.md) |  | [default to undefined]
**nfPrList** | [**Array&lt;NfPr&gt;**](NfPr.md) |  | [default to undefined]
**runner** | **string** | Run the task only on this runner; left out or empty: any runner | [optional] [default to undefined]

## Example

```typescript
import { RequestSubmitTask } from './api';

const instance: RequestSubmitTask = {
    tests,
    nfPrList,
    runner,
};
```

[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)
